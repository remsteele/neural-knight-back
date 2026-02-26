package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/remington/neural-knight-back/internal/db"
	"github.com/remington/neural-knight-back/internal/models"
	"github.com/remington/neural-knight-back/internal/repository"
)

const similarRatingMaxGap = int32(200)

type QueueService struct {
	store       *repository.Store
	gameService *GameService
}

func NewQueueService(store *repository.Store, gameService *GameService) *QueueService {
	return &QueueService{
		store:       store,
		gameService: gameService,
	}
}

func (s *QueueService) JoinQueue(ctx context.Context, requesterID uuid.UUID, req models.JoinQueueRequest) (models.QueueJoinResponse, error) {
	ratingPreference := strings.TrimSpace(req.RatingPreference)
	clockSpec, err := ParseTimeControl(req.TimeControl)
	if err != nil {
		return models.QueueJoinResponse{}, models.NewAPIError(http.StatusBadRequest, "invalid_time_control", err.Error())
	}
	timeControl := clockSpec.Canonical

	var (
		queueEntry  db.MatchmakingQueueEntry
		createdGame *db.Game
	)

	err = s.store.ExecTx(ctx, func(qtx *db.Queries) error {
		if err := s.gameService.settleTimedOutGamesForUserTx(ctx, qtx, requesterID); err != nil {
			return fmt.Errorf("settle requester timed out games: %w", err)
		}

		activeGames, err := qtx.ListActiveGamesForUser(ctx, db.ListActiveGamesForUserParams{
			WhiteUserID: requesterID,
			Limit:       1,
			Offset:      0,
		})
		if err != nil {
			return fmt.Errorf("check active games: %w", err)
		}
		if len(activeGames) > 0 {
			return models.NewAPIError(http.StatusConflict, "active_game_exists", "cannot queue while you have an active game")
		}

		requesterRating, err := qtx.GetUserRating(ctx, requesterID)
		if err != nil {
			return fmt.Errorf("get requester rating: %w", err)
		}

		queueEntry, err = qtx.UpsertQueueEntry(ctx, db.UpsertQueueEntryParams{
			UserID:           requesterID,
			RatingPreference: ratingPreference,
			TimeControl:      timeControl,
		})
		if err != nil {
			return fmt.Errorf("upsert queue entry: %w", err)
		}

		candidates, err := qtx.ListQueueCandidatesByTimeControlForUpdate(ctx, db.ListQueueCandidatesByTimeControlForUpdateParams{
			TimeControl: timeControl,
			UserID:      requesterID,
		})
		if err != nil {
			return fmt.Errorf("list queue candidates: %w", err)
		}

		for _, candidate := range candidates {
			if err := s.gameService.settleTimedOutGamesForUserTx(ctx, qtx, candidate.UserID); err != nil {
				return fmt.Errorf("settle candidate timed out games: %w", err)
			}

			candidateActive, err := qtx.ListActiveGamesForUser(ctx, db.ListActiveGamesForUserParams{
				WhiteUserID: candidate.UserID,
				Limit:       1,
				Offset:      0,
			})
			if err != nil {
				return fmt.Errorf("check candidate active games: %w", err)
			}
			if len(candidateActive) > 0 {
				if err := qtx.DeleteQueueEntryByID(ctx, candidate.ID); err != nil {
					return fmt.Errorf("delete stale candidate queue entry: %w", err)
				}
				continue
			}

			if !ratingPreferencesCompatible(ratingPreference, candidate.RatingPreference, requesterRating.Rating, candidate.Rating) {
				continue
			}

			isRated := ratingPreference != models.RatingPreferenceNoRating && candidate.RatingPreference != models.RatingPreferenceNoRating

			whiteUserID, blackUserID := assignColors(queueEntry, candidate)
			whiteEloBefore, blackEloBefore := candidate.Rating, requesterRating.Rating
			if whiteUserID == requesterID {
				whiteEloBefore = requesterRating.Rating
				blackEloBefore = candidate.Rating
			}

			game, err := qtx.CreateGame(ctx, db.CreateGameParams{
				WhiteUserID:     whiteUserID,
				BlackUserID:     blackUserID,
				TimeControl:     timeControl,
				OpeningName:     "",
				InitialFen:      "startpos",
				IsRated:         isRated,
				WhiteEloBefore:  whiteEloBefore,
				BlackEloBefore:  blackEloBefore,
				WhiteTimeLeftMs: clockSpec.BaseMs,
				BlackTimeLeftMs: clockSpec.BaseMs,
				IncrementMs:     clockSpec.IncrementMs,
			})
			if err != nil {
				return fmt.Errorf("create matched game: %w", err)
			}

			if err := qtx.DeleteQueueEntryByUser(ctx, requesterID); err != nil {
				return fmt.Errorf("delete requester queue entry: %w", err)
			}
			if err := qtx.DeleteQueueEntryByUser(ctx, candidate.UserID); err != nil {
				return fmt.Errorf("delete candidate queue entry: %w", err)
			}

			createdGame = &game
			return nil
		}

		return nil
	})
	if err != nil {
		var apiErr *models.APIError
		if errors.As(err, &apiErr) {
			return models.QueueJoinResponse{}, apiErr
		}
		return models.QueueJoinResponse{}, models.NewAPIError(http.StatusInternalServerError, "queue_join_failed", "failed to join matchmaking queue")
	}

	if createdGame != nil {
		gameResponse := models.ToGameResponse(*createdGame)
		playerCache := make(map[uuid.UUID]*models.GamePlayerResponse, 2)
		s.gameService.enrichGamePlayers(ctx, &gameResponse, playerCache)
		return models.QueueJoinResponse{
			Status: "matched",
			Game:   &gameResponse,
		}, nil
	}

	queueResponse := models.ToQueueEntryResponse(queueEntry)
	return models.QueueJoinResponse{
		Status: "queued",
		Queue:  &queueResponse,
	}, nil
}

func (s *QueueService) GetQueueStatus(ctx context.Context, requesterID uuid.UUID) (models.QueueStatusResponse, error) {
	entry, err := s.store.Queries().GetQueueEntryByUser(ctx, requesterID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return models.QueueStatusResponse{InQueue: false}, nil
		}
		return models.QueueStatusResponse{}, models.NewAPIError(http.StatusInternalServerError, "queue_status_failed", "failed to read queue status")
	}

	queueResponse := models.ToQueueEntryResponse(entry)
	return models.QueueStatusResponse{
		InQueue: true,
		Queue:   &queueResponse,
	}, nil
}

func (s *QueueService) LeaveQueue(ctx context.Context, requesterID uuid.UUID) error {
	if err := s.store.Queries().DeleteQueueEntryByUser(ctx, requesterID); err != nil {
		return models.NewAPIError(http.StatusInternalServerError, "queue_leave_failed", "failed to leave queue")
	}
	return nil
}

func ratingPreferencesCompatible(requesterPref, candidatePref string, requesterRating, candidateRating int32) bool {
	if requesterPref == models.RatingPreferenceNoRating || candidatePref == models.RatingPreferenceNoRating {
		return requesterPref == models.RatingPreferenceNoRating && candidatePref == models.RatingPreferenceNoRating
	}

	if requesterPref == models.RatingPreferenceSimilar || candidatePref == models.RatingPreferenceSimilar {
		diff := requesterRating - candidateRating
		if diff < 0 {
			diff = -diff
		}
		if diff > similarRatingMaxGap {
			return false
		}
	}

	return true
}

func assignColors(requester db.MatchmakingQueueEntry, candidate db.ListQueueCandidatesByTimeControlForUpdateRow) (whiteUserID, blackUserID uuid.UUID) {
	requesterCreated := requester.CreatedAt.Time
	candidateCreated := candidate.CreatedAt.Time

	switch {
	case requesterCreated.Before(candidateCreated):
		return requester.UserID, candidate.UserID
	case candidateCreated.Before(requesterCreated):
		return candidate.UserID, requester.UserID
	default:
		if requester.UserID.String() < candidate.UserID.String() {
			return requester.UserID, candidate.UserID
		}
		return candidate.UserID, requester.UserID
	}
}
