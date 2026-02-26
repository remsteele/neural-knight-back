package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/remington/neural-knight-back/internal/db"
	"github.com/remington/neural-knight-back/internal/models"
	"github.com/remington/neural-knight-back/internal/repository"
	"github.com/remington/neural-knight-back/internal/util"
)

const (
	challengeTTL = 7 * 24 * time.Hour
)

type SocialService struct {
	store       *repository.Store
	gameService *GameService
}

func NewSocialService(store *repository.Store, gameService *GameService) *SocialService {
	return &SocialService{
		store:       store,
		gameService: gameService,
	}
}

func (s *SocialService) TouchPresence(ctx context.Context, userID uuid.UUID) error {
	_, err := s.store.Queries().UpsertUserPresence(ctx, userID)
	return err
}

func (s *SocialService) SendFriendRequest(ctx context.Context, requesterID uuid.UUID, req models.SendFriendRequestRequest) (models.FriendRequestResponse, error) {
	username := strings.TrimSpace(req.Username)
	if username == "" {
		return models.FriendRequestResponse{}, models.NewAPIError(http.StatusBadRequest, "invalid_username", "username is required")
	}

	var response models.FriendRequestResponse
	err := s.store.ExecTx(ctx, func(qtx *db.Queries) error {
		target, err := qtx.GetUserByUsername(ctx, username)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return models.NewAPIError(http.StatusNotFound, "user_not_found", "user not found")
			}
			return fmt.Errorf("get target by username: %w", err)
		}

		if target.ID == requesterID {
			return models.NewAPIError(http.StatusBadRequest, "invalid_target", "cannot send friend request to yourself")
		}

		userA, userB := canonicalPair(requesterID, target.ID)
		if _, err := qtx.GetFriendshipByUsers(ctx, db.GetFriendshipByUsersParams{UserAID: userA, UserBID: userB}); err == nil {
			return models.NewAPIError(http.StatusConflict, "already_friends", "you are already friends")
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("check friendship: %w", err)
		}

		existingPending, err := qtx.GetPendingFriendRequestBetweenUsers(ctx, db.GetPendingFriendRequestBetweenUsersParams{
			RequesterID: requesterID,
			ReceiverID:  target.ID,
		})
		if err == nil {
			if existingPending.RequesterID == requesterID {
				return models.NewAPIError(http.StatusConflict, "friend_request_pending", "friend request already pending")
			}
			return models.NewAPIError(http.StatusConflict, "incoming_friend_request_exists", "you already have a pending request from this user")
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("check pending friend request: %w", err)
		}

		requestRow, err := qtx.CreateFriendRequest(ctx, db.CreateFriendRequestParams{
			RequesterID: requesterID,
			ReceiverID:  target.ID,
		})
		if err != nil {
			if isUniqueViolation(err) {
				return models.NewAPIError(http.StatusConflict, "friend_request_pending", "friend request already pending")
			}
			return fmt.Errorf("create friend request: %w", err)
		}

		requesterSnapshot, err := loadSocialUserTx(ctx, qtx, requesterID)
		if err != nil {
			return err
		}
		receiverSnapshot, err := loadSocialUserTx(ctx, qtx, target.ID)
		if err != nil {
			return err
		}

		if _, err := qtx.CreateNotification(ctx, db.CreateNotificationParams{
			UserID:          target.ID,
			ActorUserID:     toPGUUID(requesterID),
			Kind:            models.NotificationKindFriendRequest,
			Title:           "Friend Request",
			Message:         fmt.Sprintf("%s sent you a friend request.", socialUserLabel(requesterSnapshot)),
			FriendRequestID: toPGUUID(requestRow.ID),
			ChallengeID:     pgtype.UUID{},
			GameID:          pgtype.UUID{},
		}); err != nil {
			return fmt.Errorf("create friend request notification: %w", err)
		}

		response = buildFriendRequestResponse(requestRow, requesterSnapshot, receiverSnapshot)
		return nil
	})
	if err != nil {
		return models.FriendRequestResponse{}, asSocialAPIError(err, "friend_request_failed", "failed to send friend request")
	}

	return response, nil
}

func (s *SocialService) ListFriendRequests(ctx context.Context, userID uuid.UUID, limit, offset int32) (models.FriendRequestsResponse, error) {
	queries := s.store.Queries()
	selfSnapshot, err := loadSocialUserTx(ctx, queries, userID)
	if err != nil {
		return models.FriendRequestsResponse{}, asSocialAPIError(err, "friend_requests_failed", "failed to load friend requests")
	}

	incomingRows, err := queries.ListIncomingFriendRequests(ctx, db.ListIncomingFriendRequestsParams{
		ReceiverID: userID,
		Limit:      limit,
		Offset:     offset,
	})
	if err != nil {
		return models.FriendRequestsResponse{}, models.NewAPIError(http.StatusInternalServerError, "friend_requests_failed", "failed to load incoming requests")
	}

	outgoingRows, err := queries.ListOutgoingFriendRequests(ctx, db.ListOutgoingFriendRequestsParams{
		RequesterID: userID,
		Limit:       limit,
		Offset:      offset,
	})
	if err != nil {
		return models.FriendRequestsResponse{}, models.NewAPIError(http.StatusInternalServerError, "friend_requests_failed", "failed to load outgoing requests")
	}

	incoming := make([]models.FriendRequestResponse, 0, len(incomingRows))
	for _, row := range incomingRows {
		requester := socialUserFromRequestRow(
			row.RequesterID,
			row.Username,
			row.DisplayName,
			row.AvatarUrl,
			row.Rating,
			row.IsOnline,
			util.TimeFromPG(row.LastSeenAt),
		)

		incoming = append(incoming, models.FriendRequestResponse{
			ID:          row.ID,
			Status:      row.Status,
			Requester:   requester,
			Receiver:    selfSnapshot,
			CreatedAt:   util.TimeFromPG(row.CreatedAt),
			UpdatedAt:   util.TimeFromPG(row.UpdatedAt),
			RespondedAt: normalizeOptionalTimestamp(util.TimeFromPG(row.RespondedAt)),
		})
	}

	outgoing := make([]models.FriendRequestResponse, 0, len(outgoingRows))
	for _, row := range outgoingRows {
		receiver := socialUserFromRequestRow(
			row.ReceiverID,
			row.Username,
			row.DisplayName,
			row.AvatarUrl,
			row.Rating,
			row.IsOnline,
			util.TimeFromPG(row.LastSeenAt),
		)

		outgoing = append(outgoing, models.FriendRequestResponse{
			ID:          row.ID,
			Status:      row.Status,
			Requester:   selfSnapshot,
			Receiver:    receiver,
			CreatedAt:   util.TimeFromPG(row.CreatedAt),
			UpdatedAt:   util.TimeFromPG(row.UpdatedAt),
			RespondedAt: normalizeOptionalTimestamp(util.TimeFromPG(row.RespondedAt)),
		})
	}

	return models.FriendRequestsResponse{
		Incoming: incoming,
		Outgoing: outgoing,
		Limit:    limit,
		Offset:   offset,
	}, nil
}

func (s *SocialService) RespondFriendRequest(ctx context.Context, userID, requestID uuid.UUID, accept bool) (models.FriendRequestResponse, error) {
	var response models.FriendRequestResponse

	err := s.store.ExecTx(ctx, func(qtx *db.Queries) error {
		requestRow, err := qtx.GetFriendRequestByIDForUpdate(ctx, requestID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return models.NewAPIError(http.StatusNotFound, "friend_request_not_found", "friend request not found")
			}
			return fmt.Errorf("get friend request for update: %w", err)
		}

		if requestRow.ReceiverID != userID {
			return models.NewAPIError(http.StatusForbidden, "friend_request_forbidden", "only the receiver can respond to this request")
		}
		if requestRow.Status != models.FriendRequestStatusPending {
			return models.NewAPIError(http.StatusConflict, "friend_request_already_resolved", "friend request is already resolved")
		}

		nextStatus := models.FriendRequestStatusDeclined
		if accept {
			nextStatus = models.FriendRequestStatusAccepted
		}
		updatedRequest, err := qtx.UpdateFriendRequestStatus(ctx, db.UpdateFriendRequestStatusParams{
			ID:     requestID,
			Status: nextStatus,
		})
		if err != nil {
			return fmt.Errorf("update friend request status: %w", err)
		}

		requesterSnapshot, err := loadSocialUserTx(ctx, qtx, updatedRequest.RequesterID)
		if err != nil {
			return err
		}
		receiverSnapshot, err := loadSocialUserTx(ctx, qtx, updatedRequest.ReceiverID)
		if err != nil {
			return err
		}

		if accept {
			userA, userB := canonicalPair(updatedRequest.RequesterID, updatedRequest.ReceiverID)
			if _, err := qtx.CreateFriendship(ctx, db.CreateFriendshipParams{
				UserAID: userA,
				UserBID: userB,
			}); err != nil {
				return fmt.Errorf("create friendship: %w", err)
			}
		}

		notificationKind := models.NotificationKindFriendRequestDeclined
		notificationTitle := "Friend Request Declined"
		notificationMessage := fmt.Sprintf("%s declined your friend request.", socialUserLabel(receiverSnapshot))
		if accept {
			notificationKind = models.NotificationKindFriendRequestAccepted
			notificationTitle = "Friend Request Accepted"
			notificationMessage = fmt.Sprintf("%s accepted your friend request.", socialUserLabel(receiverSnapshot))
		}

		if _, err := qtx.CreateNotification(ctx, db.CreateNotificationParams{
			UserID:          updatedRequest.RequesterID,
			ActorUserID:     toPGUUID(updatedRequest.ReceiverID),
			Kind:            notificationKind,
			Title:           notificationTitle,
			Message:         notificationMessage,
			FriendRequestID: toPGUUID(updatedRequest.ID),
			ChallengeID:     pgtype.UUID{},
			GameID:          pgtype.UUID{},
		}); err != nil {
			return fmt.Errorf("create friend response notification: %w", err)
		}

		response = buildFriendRequestResponse(updatedRequest, requesterSnapshot, receiverSnapshot)
		return nil
	})
	if err != nil {
		return models.FriendRequestResponse{}, asSocialAPIError(err, "friend_request_response_failed", "failed to respond to friend request")
	}

	return response, nil
}

func (s *SocialService) ListFriends(ctx context.Context, userID uuid.UUID) ([]models.FriendResponse, error) {
	rows, err := s.store.Queries().ListFriendsForUser(ctx, userID)
	if err != nil {
		return nil, models.NewAPIError(http.StatusInternalServerError, "friends_list_failed", "failed to load friends")
	}

	friends := make([]models.FriendResponse, 0, len(rows))
	for _, row := range rows {
		friends = append(friends, models.FriendResponse{
			FriendshipID: row.FriendshipID,
			Friend: socialUserFromRequestRow(
				row.FriendUserID,
				row.Username,
				row.DisplayName,
				row.AvatarUrl,
				row.Rating,
				row.IsOnline,
				util.TimeFromPG(row.LastSeenAt),
			),
			ConnectedAt: util.TimeFromPG(row.CreatedAt),
		})
	}

	return friends, nil
}

func (s *SocialService) RemoveFriend(ctx context.Context, userID, friendUserID uuid.UUID) error {
	if userID == friendUserID {
		return models.NewAPIError(http.StatusBadRequest, "invalid_friend_id", "cannot remove yourself")
	}

	userA, userB := canonicalPair(userID, friendUserID)
	queries := s.store.Queries()
	if _, err := queries.GetFriendshipByUsers(ctx, db.GetFriendshipByUsersParams{
		UserAID: userA,
		UserBID: userB,
	}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return models.NewAPIError(http.StatusNotFound, "friendship_not_found", "friendship not found")
		}
		return models.NewAPIError(http.StatusInternalServerError, "friend_remove_failed", "failed to load friendship")
	}

	if err := queries.DeleteFriendshipByUsers(ctx, db.DeleteFriendshipByUsersParams{
		UserAID: userA,
		UserBID: userB,
	}); err != nil {
		return models.NewAPIError(http.StatusInternalServerError, "friend_remove_failed", "failed to remove friend")
	}
	return nil
}

func (s *SocialService) CreateChallenge(ctx context.Context, userID uuid.UUID, req models.CreateChallengeRequest) (models.ChallengeResponse, error) {
	opponentID, err := uuid.Parse(strings.TrimSpace(req.OpponentID))
	if err != nil {
		return models.ChallengeResponse{}, models.NewAPIError(http.StatusBadRequest, "invalid_opponent", "invalid opponent id")
	}

	var sourceGameID uuid.UUID
	if strings.TrimSpace(req.SourceGameID) != "" {
		parsedSource, err := uuid.Parse(strings.TrimSpace(req.SourceGameID))
		if err != nil {
			return models.ChallengeResponse{}, models.NewAPIError(http.StatusBadRequest, "invalid_source_game_id", "invalid source game id")
		}
		sourceGameID = parsedSource
	}

	options := challengeCreateOptions{
		TimeControl:  req.TimeControl,
		OpeningName:  req.OpeningName,
		InitialFEN:   req.InitialFEN,
		IsRated:      req.IsRated,
		SourceGameID: sourceGameID,
	}

	return s.createChallenge(ctx, userID, opponentID, options)
}

func (s *SocialService) CreateRematchChallenge(ctx context.Context, userID, gameID uuid.UUID, req models.CreateRematchRequest) (models.ChallengeResponse, error) {
	game, err := s.store.Queries().GetGameByID(ctx, gameID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return models.ChallengeResponse{}, models.NewAPIError(http.StatusNotFound, "game_not_found", "game not found")
		}
		return models.ChallengeResponse{}, models.NewAPIError(http.StatusInternalServerError, "rematch_failed", "failed to load game")
	}

	if game.WhiteUserID != userID && game.BlackUserID != userID {
		return models.ChallengeResponse{}, models.NewAPIError(http.StatusForbidden, "not_a_participant", "only participants can request a rematch")
	}
	if game.Status != "finished" && game.Status != "aborted" {
		return models.ChallengeResponse{}, models.NewAPIError(http.StatusConflict, "game_not_finished", "rematch is available only for completed games")
	}

	opponentID := game.WhiteUserID
	if opponentID == userID {
		opponentID = game.BlackUserID
	}

	options := challengeCreateOptions{
		TimeControl:         req.TimeControl,
		OpeningName:         "",
		InitialFEN:          "startpos",
		IsRated:             req.IsRated,
		SourceGameID:        gameID,
		FallbackTimeControl: game.TimeControl,
		FallbackIsRated:     game.IsRated,
	}

	response, err := s.createChallenge(ctx, userID, opponentID, options)
	if err != nil {
		return models.ChallengeResponse{}, err
	}
	return response, nil
}

func (s *SocialService) ListChallenges(ctx context.Context, userID uuid.UUID, limit, offset int32) (models.ChallengeListResponse, error) {
	queries := s.store.Queries()
	if err := queries.ExpirePendingGameChallenges(ctx); err != nil {
		return models.ChallengeListResponse{}, models.NewAPIError(http.StatusInternalServerError, "challenges_list_failed", "failed to expire old challenges")
	}

	selfSnapshot, err := loadSocialUserTx(ctx, queries, userID)
	if err != nil {
		return models.ChallengeListResponse{}, asSocialAPIError(err, "challenges_list_failed", "failed to load challenge context")
	}

	incomingRows, err := queries.ListIncomingGameChallenges(ctx, db.ListIncomingGameChallengesParams{
		ChallengeeID: userID,
		Limit:        limit,
		Offset:       offset,
	})
	if err != nil {
		return models.ChallengeListResponse{}, models.NewAPIError(http.StatusInternalServerError, "challenges_list_failed", "failed to load incoming challenges")
	}

	outgoingRows, err := queries.ListOutgoingGameChallenges(ctx, db.ListOutgoingGameChallengesParams{
		ChallengerID: userID,
		Limit:        limit,
		Offset:       offset,
	})
	if err != nil {
		return models.ChallengeListResponse{}, models.NewAPIError(http.StatusInternalServerError, "challenges_list_failed", "failed to load outgoing challenges")
	}

	incoming := make([]models.ChallengeResponse, 0, len(incomingRows))
	for _, row := range incomingRows {
		challenger := socialUserFromRequestRow(
			row.ChallengerID,
			row.Username,
			row.DisplayName,
			row.AvatarUrl,
			row.Rating,
			row.IsOnline,
			util.TimeFromPG(row.LastSeenAt),
		)
		incoming = append(incoming, challengeResponseFromRowIncoming(row, challenger, selfSnapshot))
	}

	outgoing := make([]models.ChallengeResponse, 0, len(outgoingRows))
	for _, row := range outgoingRows {
		challengee := socialUserFromRequestRow(
			row.ChallengeeID,
			row.Username,
			row.DisplayName,
			row.AvatarUrl,
			row.Rating,
			row.IsOnline,
			util.TimeFromPG(row.LastSeenAt),
		)
		outgoing = append(outgoing, challengeResponseFromRowOutgoing(row, selfSnapshot, challengee))
	}

	return models.ChallengeListResponse{
		Incoming: incoming,
		Outgoing: outgoing,
		Limit:    limit,
		Offset:   offset,
	}, nil
}

func (s *SocialService) AcceptChallenge(ctx context.Context, userID, challengeID uuid.UUID) (models.ChallengeActionResponse, error) {
	var (
		challengeResponse models.ChallengeResponse
		gameResponse      *models.GameResponse
	)

	err := s.store.ExecTx(ctx, func(qtx *db.Queries) error {
		if err := qtx.ExpirePendingGameChallenges(ctx); err != nil {
			return fmt.Errorf("expire pending challenges: %w", err)
		}

		challengeRow, err := qtx.GetGameChallengeByIDForUpdate(ctx, challengeID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return models.NewAPIError(http.StatusNotFound, "challenge_not_found", "challenge not found")
			}
			return fmt.Errorf("get challenge for update: %w", err)
		}

		if challengeRow.ChallengeeID != userID {
			return models.NewAPIError(http.StatusForbidden, "challenge_forbidden", "only the challenge recipient can accept")
		}
		if challengeRow.Status != models.ChallengeStatusPending {
			return models.NewAPIError(http.StatusConflict, "challenge_not_pending", "challenge is no longer pending")
		}
		if challengeRow.ExpiresAt.Valid && challengeRow.ExpiresAt.Time.UTC().Before(time.Now().UTC()) {
			return models.NewAPIError(http.StatusConflict, "challenge_expired", "challenge has expired")
		}

		gameRow, err := s.createGameFromChallengeTx(ctx, qtx, challengeRow)
		if err != nil {
			return err
		}

		updatedChallenge, err := qtx.UpdateGameChallengeStatus(ctx, db.UpdateGameChallengeStatusParams{
			ID:     challengeID,
			Status: models.ChallengeStatusAccepted,
		})
		if err != nil {
			return fmt.Errorf("update challenge status accepted: %w", err)
		}

		challengerSnapshot, err := loadSocialUserTx(ctx, qtx, updatedChallenge.ChallengerID)
		if err != nil {
			return err
		}
		challengeeSnapshot, err := loadSocialUserTx(ctx, qtx, updatedChallenge.ChallengeeID)
		if err != nil {
			return err
		}

		notificationKind := models.NotificationKindChallengeAccepted
		notificationTitle := "Challenge Accepted"
		if updatedChallenge.SourceGameID.Valid {
			notificationKind = models.NotificationKindRematchAccepted
			notificationTitle = "Rematch Accepted"
		}
		if _, err := qtx.CreateNotification(ctx, db.CreateNotificationParams{
			UserID:          updatedChallenge.ChallengerID,
			ActorUserID:     toPGUUID(updatedChallenge.ChallengeeID),
			Kind:            notificationKind,
			Title:           notificationTitle,
			Message:         fmt.Sprintf("%s accepted your challenge.", socialUserLabel(challengeeSnapshot)),
			FriendRequestID: pgtype.UUID{},
			ChallengeID:     toPGUUID(updatedChallenge.ID),
			GameID:          toPGUUID(gameRow.ID),
		}); err != nil {
			return fmt.Errorf("create challenge accepted notification: %w", err)
		}

		game := models.ToGameResponse(gameRow)
		playerCache := make(map[uuid.UUID]*models.GamePlayerResponse, 2)
		s.gameService.enrichGamePlayers(ctx, &game, playerCache)

		gameResponse = &game
		challengeResponse = buildChallengeResponse(updatedChallenge, challengerSnapshot, challengeeSnapshot)
		return nil
	})
	if err != nil {
		return models.ChallengeActionResponse{}, asSocialAPIError(err, "challenge_accept_failed", "failed to accept challenge")
	}

	return models.ChallengeActionResponse{
		Challenge: challengeResponse,
		Game:      gameResponse,
	}, nil
}

func (s *SocialService) DeclineChallenge(ctx context.Context, userID, challengeID uuid.UUID) (models.ChallengeActionResponse, error) {
	var challengeResponse models.ChallengeResponse

	err := s.store.ExecTx(ctx, func(qtx *db.Queries) error {
		if err := qtx.ExpirePendingGameChallenges(ctx); err != nil {
			return fmt.Errorf("expire pending challenges: %w", err)
		}

		challengeRow, err := qtx.GetGameChallengeByIDForUpdate(ctx, challengeID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return models.NewAPIError(http.StatusNotFound, "challenge_not_found", "challenge not found")
			}
			return fmt.Errorf("get challenge for update: %w", err)
		}
		if challengeRow.ChallengeeID != userID {
			return models.NewAPIError(http.StatusForbidden, "challenge_forbidden", "only the challenge recipient can decline")
		}
		if challengeRow.Status != models.ChallengeStatusPending {
			return models.NewAPIError(http.StatusConflict, "challenge_not_pending", "challenge is no longer pending")
		}

		updatedChallenge, err := qtx.UpdateGameChallengeStatus(ctx, db.UpdateGameChallengeStatusParams{
			ID:     challengeID,
			Status: models.ChallengeStatusDeclined,
		})
		if err != nil {
			return fmt.Errorf("update challenge status declined: %w", err)
		}

		challengerSnapshot, err := loadSocialUserTx(ctx, qtx, updatedChallenge.ChallengerID)
		if err != nil {
			return err
		}
		challengeeSnapshot, err := loadSocialUserTx(ctx, qtx, updatedChallenge.ChallengeeID)
		if err != nil {
			return err
		}

		if _, err := qtx.CreateNotification(ctx, db.CreateNotificationParams{
			UserID:          updatedChallenge.ChallengerID,
			ActorUserID:     toPGUUID(updatedChallenge.ChallengeeID),
			Kind:            models.NotificationKindChallengeDeclined,
			Title:           "Challenge Declined",
			Message:         fmt.Sprintf("%s declined your challenge.", socialUserLabel(challengeeSnapshot)),
			FriendRequestID: pgtype.UUID{},
			ChallengeID:     toPGUUID(updatedChallenge.ID),
			GameID:          pgtype.UUID{},
		}); err != nil {
			return fmt.Errorf("create challenge declined notification: %w", err)
		}

		challengeResponse = buildChallengeResponse(updatedChallenge, challengerSnapshot, challengeeSnapshot)
		return nil
	})
	if err != nil {
		return models.ChallengeActionResponse{}, asSocialAPIError(err, "challenge_decline_failed", "failed to decline challenge")
	}

	return models.ChallengeActionResponse{Challenge: challengeResponse}, nil
}

func (s *SocialService) CancelChallenge(ctx context.Context, userID, challengeID uuid.UUID) (models.ChallengeActionResponse, error) {
	var challengeResponse models.ChallengeResponse

	err := s.store.ExecTx(ctx, func(qtx *db.Queries) error {
		if err := qtx.ExpirePendingGameChallenges(ctx); err != nil {
			return fmt.Errorf("expire pending challenges: %w", err)
		}

		challengeRow, err := qtx.GetGameChallengeByIDForUpdate(ctx, challengeID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return models.NewAPIError(http.StatusNotFound, "challenge_not_found", "challenge not found")
			}
			return fmt.Errorf("get challenge for update: %w", err)
		}
		if challengeRow.ChallengerID != userID {
			return models.NewAPIError(http.StatusForbidden, "challenge_forbidden", "only the challenger can cancel")
		}
		if challengeRow.Status != models.ChallengeStatusPending {
			return models.NewAPIError(http.StatusConflict, "challenge_not_pending", "challenge is no longer pending")
		}

		updatedChallenge, err := qtx.UpdateGameChallengeStatus(ctx, db.UpdateGameChallengeStatusParams{
			ID:     challengeID,
			Status: models.ChallengeStatusCanceled,
		})
		if err != nil {
			return fmt.Errorf("cancel challenge: %w", err)
		}

		challengerSnapshot, err := loadSocialUserTx(ctx, qtx, updatedChallenge.ChallengerID)
		if err != nil {
			return err
		}
		challengeeSnapshot, err := loadSocialUserTx(ctx, qtx, updatedChallenge.ChallengeeID)
		if err != nil {
			return err
		}

		challengeResponse = buildChallengeResponse(updatedChallenge, challengerSnapshot, challengeeSnapshot)
		return nil
	})
	if err != nil {
		return models.ChallengeActionResponse{}, asSocialAPIError(err, "challenge_cancel_failed", "failed to cancel challenge")
	}

	return models.ChallengeActionResponse{Challenge: challengeResponse}, nil
}

func (s *SocialService) ListNotifications(ctx context.Context, userID uuid.UUID, limit, offset int32) (models.NotificationsResponse, error) {
	rows, err := s.store.Queries().ListNotificationsForUser(ctx, db.ListNotificationsForUserParams{
		UserID: userID,
		Limit:  limit,
		Offset: offset,
	})
	if err != nil {
		return models.NotificationsResponse{}, models.NewAPIError(http.StatusInternalServerError, "notifications_failed", "failed to load notifications")
	}

	unreadCount, err := s.store.Queries().CountUnreadNotifications(ctx, userID)
	if err != nil {
		return models.NotificationsResponse{}, models.NewAPIError(http.StatusInternalServerError, "notifications_failed", "failed to count unread notifications")
	}

	items := make([]models.NotificationResponse, 0, len(rows))
	for _, row := range rows {
		var actor *models.SocialUserResponse
		if row.ActorUserID.Valid {
			actor = &models.SocialUserResponse{
				UserID:      uuidFromPG(row.ActorUserID),
				Username:    textFromPG(row.ActorUsername),
				DisplayName: textFromPG(row.ActorDisplayName),
				AvatarURL:   textFromPG(row.ActorAvatarUrl),
				Rating:      0,
				IsOnline:    false,
				LastSeenAt:  time.Time{},
			}
		}

		items = append(items, models.NotificationResponse{
			ID:              row.ID,
			Kind:            row.Kind,
			Title:           row.Title,
			Message:         row.Message,
			Actor:           actor,
			FriendRequestID: uuidFromPG(row.FriendRequestID),
			ChallengeID:     uuidFromPG(row.ChallengeID),
			GameID:          uuidFromPG(row.GameID),
			IsRead:          row.IsRead,
			CreatedAt:       util.TimeFromPG(row.CreatedAt),
			ReadAt:          normalizeOptionalTimestamp(util.TimeFromPG(row.ReadAt)),
		})
	}

	return models.NotificationsResponse{
		Items:       items,
		Limit:       limit,
		Offset:      offset,
		UnreadCount: unreadCount,
	}, nil
}

func (s *SocialService) MarkNotificationRead(ctx context.Context, userID, notificationID uuid.UUID) (models.NotificationResponse, error) {
	updated, err := s.store.Queries().MarkNotificationRead(ctx, db.MarkNotificationReadParams{
		ID:     notificationID,
		UserID: userID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return models.NotificationResponse{}, models.NewAPIError(http.StatusNotFound, "notification_not_found", "notification not found")
		}
		return models.NotificationResponse{}, models.NewAPIError(http.StatusInternalServerError, "notification_mark_failed", "failed to mark notification as read")
	}

	return models.NotificationResponse{
		ID:              updated.ID,
		Kind:            updated.Kind,
		Title:           updated.Title,
		Message:         updated.Message,
		Actor:           nil,
		FriendRequestID: uuidFromPG(updated.FriendRequestID),
		ChallengeID:     uuidFromPG(updated.ChallengeID),
		GameID:          uuidFromPG(updated.GameID),
		IsRead:          updated.IsRead,
		CreatedAt:       util.TimeFromPG(updated.CreatedAt),
		ReadAt:          normalizeOptionalTimestamp(util.TimeFromPG(updated.ReadAt)),
	}, nil
}

func (s *SocialService) MarkAllNotificationsRead(ctx context.Context, userID uuid.UUID) error {
	if err := s.store.Queries().MarkAllNotificationsRead(ctx, userID); err != nil {
		return models.NewAPIError(http.StatusInternalServerError, "notification_mark_all_failed", "failed to mark notifications as read")
	}
	return nil
}

func (s *SocialService) Overview(ctx context.Context, userID uuid.UUID, limit, offset int32) (models.SocialOverviewResponse, error) {
	friends, err := s.ListFriends(ctx, userID)
	if err != nil {
		return models.SocialOverviewResponse{}, err
	}

	requests, err := s.ListFriendRequests(ctx, userID, limit, offset)
	if err != nil {
		return models.SocialOverviewResponse{}, err
	}

	challenges, err := s.ListChallenges(ctx, userID, limit, offset)
	if err != nil {
		return models.SocialOverviewResponse{}, err
	}

	unread, err := s.store.Queries().CountUnreadNotifications(ctx, userID)
	if err != nil {
		return models.SocialOverviewResponse{}, models.NewAPIError(http.StatusInternalServerError, "social_overview_failed", "failed to load notification summary")
	}

	return models.SocialOverviewResponse{
		Friends:             friends,
		IncomingRequests:    requests.Incoming,
		OutgoingRequests:    requests.Outgoing,
		IncomingChallenges:  challenges.Incoming,
		OutgoingChallenges:  challenges.Outgoing,
		UnreadNotifications: unread,
	}, nil
}

type challengeCreateOptions struct {
	TimeControl         string
	OpeningName         string
	InitialFEN          string
	IsRated             *bool
	SourceGameID        uuid.UUID
	FallbackTimeControl string
	FallbackIsRated     bool
}

func (s *SocialService) createChallenge(ctx context.Context, userID, opponentID uuid.UUID, options challengeCreateOptions) (models.ChallengeResponse, error) {
	if opponentID == userID {
		return models.ChallengeResponse{}, models.NewAPIError(http.StatusBadRequest, "invalid_opponent", "cannot challenge yourself")
	}

	rawTimeControl := strings.TrimSpace(options.TimeControl)
	if rawTimeControl == "" {
		rawTimeControl = strings.TrimSpace(options.FallbackTimeControl)
	}
	clockSpec, err := ParseTimeControl(rawTimeControl)
	if err != nil {
		return models.ChallengeResponse{}, models.NewAPIError(http.StatusBadRequest, "invalid_time_control", err.Error())
	}

	initialFEN := normalizedInitialFEN(options.InitialFEN)
	if err := s.gameService.validator.ValidateInitialFEN(initialFEN); err != nil {
		return models.ChallengeResponse{}, models.NewAPIError(http.StatusBadRequest, "invalid_initial_fen", err.Error())
	}

	isRated := options.FallbackIsRated
	if options.IsRated != nil {
		isRated = *options.IsRated
	}

	var response models.ChallengeResponse
	err = s.store.ExecTx(ctx, func(qtx *db.Queries) error {
		if _, err := qtx.GetUserByID(ctx, opponentID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return models.NewAPIError(http.StatusNotFound, "opponent_not_found", "opponent not found")
			}
			return fmt.Errorf("load opponent: %w", err)
		}

		if options.SourceGameID == uuid.Nil {
			userA, userB := canonicalPair(userID, opponentID)
			if _, err := qtx.GetFriendshipByUsers(ctx, db.GetFriendshipByUsersParams{
				UserAID: userA,
				UserBID: userB,
			}); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return models.NewAPIError(http.StatusForbidden, "not_friends", "you can only send direct challenges to friends")
				}
				return fmt.Errorf("check friendship before challenge: %w", err)
			}
		} else {
			sourceGame, err := qtx.GetGameByID(ctx, options.SourceGameID)
			if err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return models.NewAPIError(http.StatusNotFound, "game_not_found", "source game not found")
				}
				return fmt.Errorf("load source game: %w", err)
			}
			validPair := (sourceGame.WhiteUserID == userID && sourceGame.BlackUserID == opponentID) ||
				(sourceGame.WhiteUserID == opponentID && sourceGame.BlackUserID == userID)
			if !validPair {
				return models.NewAPIError(http.StatusForbidden, "invalid_rematch_pair", "rematch opponent is not a participant in the source game")
			}
		}

		if err := qtx.ExpirePendingGameChallenges(ctx); err != nil {
			return fmt.Errorf("expire pending challenges: %w", err)
		}

		if existingChallenge, err := qtx.GetPendingOutgoingChallenge(ctx, db.GetPendingOutgoingChallengeParams{
			ChallengerID: userID,
			ChallengeeID: opponentID,
		}); err == nil {
			challengerSnapshot, err := loadSocialUserTx(ctx, qtx, existingChallenge.ChallengerID)
			if err != nil {
				return err
			}
			challengeeSnapshot, err := loadSocialUserTx(ctx, qtx, existingChallenge.ChallengeeID)
			if err != nil {
				return err
			}

			// Treat duplicate "challenge friend" clicks as idempotent.
			response = buildChallengeResponse(existingChallenge, challengerSnapshot, challengeeSnapshot)
			return nil
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("check existing pending challenge: %w", err)
		}

		challengeRow, err := qtx.CreateGameChallenge(ctx, db.CreateGameChallengeParams{
			ChallengerID: userID,
			ChallengeeID: opponentID,
			TimeControl:  clockSpec.Canonical,
			OpeningName:  strings.TrimSpace(options.OpeningName),
			InitialFen:   initialFEN,
			IsRated:      isRated,
			SourceGameID: toPGUUID(options.SourceGameID),
			ExpiresAt:    toPGTimestamp(time.Now().UTC().Add(challengeTTL)),
		})
		if err != nil {
			return fmt.Errorf("create challenge: %w", err)
		}

		challengerSnapshot, err := loadSocialUserTx(ctx, qtx, challengeRow.ChallengerID)
		if err != nil {
			return err
		}
		challengeeSnapshot, err := loadSocialUserTx(ctx, qtx, challengeRow.ChallengeeID)
		if err != nil {
			return err
		}

		notificationKind := models.NotificationKindChallengeReceived
		notificationTitle := "New Challenge"
		notificationMessage := fmt.Sprintf("%s challenged you to a game.", socialUserLabel(challengerSnapshot))
		if challengeRow.SourceGameID.Valid {
			notificationKind = models.NotificationKindRematchReceived
			notificationTitle = "Rematch Requested"
			notificationMessage = fmt.Sprintf("%s requested a rematch.", socialUserLabel(challengerSnapshot))
		}

		if _, err := qtx.CreateNotification(ctx, db.CreateNotificationParams{
			UserID:          challengeRow.ChallengeeID,
			ActorUserID:     toPGUUID(challengeRow.ChallengerID),
			Kind:            notificationKind,
			Title:           notificationTitle,
			Message:         notificationMessage,
			FriendRequestID: pgtype.UUID{},
			ChallengeID:     toPGUUID(challengeRow.ID),
			GameID:          toPGUUID(uuidFromPG(challengeRow.SourceGameID)),
		}); err != nil {
			return fmt.Errorf("create challenge notification: %w", err)
		}

		response = buildChallengeResponse(challengeRow, challengerSnapshot, challengeeSnapshot)
		return nil
	})
	if err != nil {
		return models.ChallengeResponse{}, asSocialAPIError(err, "challenge_create_failed", "failed to create challenge")
	}

	return response, nil
}

func (s *SocialService) createGameFromChallengeTx(ctx context.Context, qtx *db.Queries, challenge db.GameChallenge) (db.Game, error) {
	if err := s.gameService.settleTimedOutGamesForUserTx(ctx, qtx, challenge.ChallengerID); err != nil {
		return db.Game{}, fmt.Errorf("settle challenger timed out games: %w", err)
	}
	if err := s.gameService.settleTimedOutGamesForUserTx(ctx, qtx, challenge.ChallengeeID); err != nil {
		return db.Game{}, fmt.Errorf("settle challengee timed out games: %w", err)
	}

	challengerActive, err := qtx.ListActiveGamesForUser(ctx, db.ListActiveGamesForUserParams{
		WhiteUserID: challenge.ChallengerID,
		Limit:       1,
		Offset:      0,
	})
	if err != nil {
		return db.Game{}, fmt.Errorf("check challenger active games: %w", err)
	}
	if len(challengerActive) > 0 {
		return db.Game{}, models.NewAPIError(http.StatusConflict, "active_game_exists", "challenger already has an active game")
	}

	challengeeActive, err := qtx.ListActiveGamesForUser(ctx, db.ListActiveGamesForUserParams{
		WhiteUserID: challenge.ChallengeeID,
		Limit:       1,
		Offset:      0,
	})
	if err != nil {
		return db.Game{}, fmt.Errorf("check challengee active games: %w", err)
	}
	if len(challengeeActive) > 0 {
		return db.Game{}, models.NewAPIError(http.StatusConflict, "active_game_exists", "challengee already has an active game")
	}

	clockSpec, err := ParseTimeControl(challenge.TimeControl)
	if err != nil {
		return db.Game{}, models.NewAPIError(http.StatusInternalServerError, "invalid_challenge_clock", "challenge has invalid time control")
	}

	whiteUserID := challenge.ChallengerID
	blackUserID := challenge.ChallengeeID
	if challenge.SourceGameID.Valid {
		sourceGame, err := qtx.GetGameByID(ctx, uuidFromPG(challenge.SourceGameID))
		if err == nil {
			validPair := (sourceGame.WhiteUserID == challenge.ChallengerID && sourceGame.BlackUserID == challenge.ChallengeeID) ||
				(sourceGame.WhiteUserID == challenge.ChallengeeID && sourceGame.BlackUserID == challenge.ChallengerID)
			if validPair {
				whiteUserID = sourceGame.BlackUserID
				blackUserID = sourceGame.WhiteUserID
			}
		}
	}

	challengerRating, err := qtx.GetUserRating(ctx, challenge.ChallengerID)
	if err != nil {
		return db.Game{}, fmt.Errorf("load challenger rating: %w", err)
	}
	challengeeRating, err := qtx.GetUserRating(ctx, challenge.ChallengeeID)
	if err != nil {
		return db.Game{}, fmt.Errorf("load challengee rating: %w", err)
	}

	whiteEloBefore := challengerRating.Rating
	blackEloBefore := challengeeRating.Rating
	if whiteUserID == challenge.ChallengeeID {
		whiteEloBefore = challengeeRating.Rating
		blackEloBefore = challengerRating.Rating
	}

	game, err := qtx.CreateGame(ctx, db.CreateGameParams{
		WhiteUserID:     whiteUserID,
		BlackUserID:     blackUserID,
		TimeControl:     clockSpec.Canonical,
		OpeningName:     challenge.OpeningName,
		InitialFen:      challenge.InitialFen,
		IsRated:         challenge.IsRated,
		WhiteEloBefore:  whiteEloBefore,
		BlackEloBefore:  blackEloBefore,
		WhiteTimeLeftMs: clockSpec.BaseMs,
		BlackTimeLeftMs: clockSpec.BaseMs,
		IncrementMs:     clockSpec.IncrementMs,
	})
	if err != nil {
		return db.Game{}, fmt.Errorf("create game from challenge: %w", err)
	}

	return game, nil
}

func loadSocialUserTx(ctx context.Context, qtx *db.Queries, userID uuid.UUID) (models.SocialUserResponse, error) {
	row, err := qtx.GetSocialUserByID(ctx, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return models.SocialUserResponse{}, models.NewAPIError(http.StatusNotFound, "user_not_found", "user not found")
		}
		return models.SocialUserResponse{}, fmt.Errorf("load social user: %w", err)
	}
	return models.SocialUserResponse{
		UserID:      row.UserID,
		Username:    row.Username,
		DisplayName: row.DisplayName,
		AvatarURL:   row.AvatarUrl,
		Rating:      row.Rating,
		IsOnline:    row.IsOnline,
		LastSeenAt:  normalizeOptionalTimestamp(util.TimeFromPG(row.LastSeenAt)),
	}, nil
}

func buildFriendRequestResponse(request db.FriendRequest, requester, receiver models.SocialUserResponse) models.FriendRequestResponse {
	return models.FriendRequestResponse{
		ID:          request.ID,
		Status:      request.Status,
		Requester:   requester,
		Receiver:    receiver,
		CreatedAt:   util.TimeFromPG(request.CreatedAt),
		UpdatedAt:   util.TimeFromPG(request.UpdatedAt),
		RespondedAt: normalizeOptionalTimestamp(util.TimeFromPG(request.RespondedAt)),
	}
}

func buildChallengeResponse(challenge db.GameChallenge, challenger, challengee models.SocialUserResponse) models.ChallengeResponse {
	return models.ChallengeResponse{
		ID:           challenge.ID,
		Status:       challenge.Status,
		TimeControl:  challenge.TimeControl,
		OpeningName:  challenge.OpeningName,
		InitialFEN:   challenge.InitialFen,
		IsRated:      challenge.IsRated,
		SourceGameID: uuidFromPG(challenge.SourceGameID),
		CreatedAt:    util.TimeFromPG(challenge.CreatedAt),
		UpdatedAt:    util.TimeFromPG(challenge.UpdatedAt),
		RespondedAt:  normalizeOptionalTimestamp(util.TimeFromPG(challenge.RespondedAt)),
		ExpiresAt:    util.TimeFromPG(challenge.ExpiresAt),
		Challenger:   challenger,
		Challengee:   challengee,
	}
}

func challengeResponseFromRowIncoming(row db.ListIncomingGameChallengesRow, challenger, challengee models.SocialUserResponse) models.ChallengeResponse {
	return models.ChallengeResponse{
		ID:           row.ID,
		Status:       row.Status,
		TimeControl:  row.TimeControl,
		OpeningName:  row.OpeningName,
		InitialFEN:   row.InitialFen,
		IsRated:      row.IsRated,
		SourceGameID: uuidFromPG(row.SourceGameID),
		CreatedAt:    util.TimeFromPG(row.CreatedAt),
		UpdatedAt:    util.TimeFromPG(row.UpdatedAt),
		RespondedAt:  normalizeOptionalTimestamp(util.TimeFromPG(row.RespondedAt)),
		ExpiresAt:    util.TimeFromPG(row.ExpiresAt),
		Challenger:   challenger,
		Challengee:   challengee,
	}
}

func challengeResponseFromRowOutgoing(row db.ListOutgoingGameChallengesRow, challenger, challengee models.SocialUserResponse) models.ChallengeResponse {
	return models.ChallengeResponse{
		ID:           row.ID,
		Status:       row.Status,
		TimeControl:  row.TimeControl,
		OpeningName:  row.OpeningName,
		InitialFEN:   row.InitialFen,
		IsRated:      row.IsRated,
		SourceGameID: uuidFromPG(row.SourceGameID),
		CreatedAt:    util.TimeFromPG(row.CreatedAt),
		UpdatedAt:    util.TimeFromPG(row.UpdatedAt),
		RespondedAt:  normalizeOptionalTimestamp(util.TimeFromPG(row.RespondedAt)),
		ExpiresAt:    util.TimeFromPG(row.ExpiresAt),
		Challenger:   challenger,
		Challengee:   challengee,
	}
}

func socialUserFromRequestRow(
	userID uuid.UUID,
	username,
	displayName,
	avatarURL string,
	rating int32,
	isOnline bool,
	lastSeenAt time.Time,
) models.SocialUserResponse {
	return models.SocialUserResponse{
		UserID:      userID,
		Username:    username,
		DisplayName: displayName,
		AvatarURL:   avatarURL,
		Rating:      rating,
		IsOnline:    isOnline,
		LastSeenAt:  normalizeOptionalTimestamp(lastSeenAt),
	}
}

func canonicalPair(a, b uuid.UUID) (uuid.UUID, uuid.UUID) {
	if a.String() < b.String() {
		return a, b
	}
	return b, a
}

func socialUserLabel(user models.SocialUserResponse) string {
	if strings.TrimSpace(user.DisplayName) != "" {
		return user.DisplayName
	}
	if strings.TrimSpace(user.Username) != "" {
		return user.Username
	}
	return "A player"
}

func toPGTimestamp(value time.Time) pgtype.Timestamptz {
	if value.IsZero() {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: value.UTC(), Valid: true}
}

func toPGUUID(id uuid.UUID) pgtype.UUID {
	if id == uuid.Nil {
		return pgtype.UUID{}
	}
	return pgtype.UUID{Bytes: id, Valid: true}
}

func uuidFromPG(value pgtype.UUID) uuid.UUID {
	if !value.Valid {
		return uuid.Nil
	}
	var out uuid.UUID
	copy(out[:], value.Bytes[:])
	return out
}

func textFromPG(value pgtype.Text) string {
	if !value.Valid {
		return ""
	}
	return value.String
}

func normalizeOptionalTimestamp(value time.Time) time.Time {
	if value.IsZero() {
		return time.Time{}
	}
	if value.Unix() <= 0 {
		return time.Time{}
	}
	return value.UTC()
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func asSocialAPIError(err error, fallbackCode, fallbackMessage string) error {
	var apiErr *models.APIError
	if errors.As(err, &apiErr) {
		return apiErr
	}
	return models.NewAPIError(http.StatusInternalServerError, fallbackCode, fallbackMessage)
}
