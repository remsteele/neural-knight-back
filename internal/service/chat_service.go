package service

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/remington/neural-knight-back/internal/db"
	"github.com/remington/neural-knight-back/internal/models"
	"github.com/remington/neural-knight-back/internal/repository"
)

type ChatService struct {
	store *repository.Store
}

func NewChatService(store *repository.Store) *ChatService {
	return &ChatService{store: store}
}

func (s *ChatService) PostMessage(ctx context.Context, requesterID, gameID uuid.UUID, message string) (models.ChatMessageResponse, error) {
	queries := s.store.Queries()
	isParticipant, err := queries.IsGameParticipant(ctx, db.IsGameParticipantParams{
		ID:          gameID,
		WhiteUserID: requesterID,
	})
	if err != nil {
		return models.ChatMessageResponse{}, models.NewAPIError(http.StatusInternalServerError, "chat_post_failed", "failed to validate game participant")
	}
	if !isParticipant {
		return models.ChatMessageResponse{}, models.NewAPIError(http.StatusForbidden, "not_a_participant", "only participants can chat in this game")
	}

	created, err := queries.CreateGameChatMessage(ctx, db.CreateGameChatMessageParams{
		GameID:  gameID,
		UserID:  requesterID,
		Message: strings.TrimSpace(message),
	})
	if err != nil {
		return models.ChatMessageResponse{}, models.NewAPIError(http.StatusInternalServerError, "chat_post_failed", "failed to post message")
	}

	user, err := queries.GetUserByID(ctx, requesterID)
	if err != nil {
		return models.ChatMessageResponse{}, models.NewAPIError(http.StatusInternalServerError, "chat_post_failed", "failed to load chat user")
	}
	profile, err := queries.GetUserProfile(ctx, requesterID)
	if err != nil {
		return models.ChatMessageResponse{}, models.NewAPIError(http.StatusInternalServerError, "chat_post_failed", "failed to load chat profile")
	}

	return models.ChatMessageResponse{
		ID:          created.ID,
		GameID:      created.GameID,
		UserID:      created.UserID,
		Username:    user.Username,
		DisplayName: profile.DisplayName,
		AvatarURL:   profile.AvatarUrl,
		Message:     created.Message,
		CreatedAt:   created.CreatedAt.Time.UTC(),
	}, nil
}

func (s *ChatService) ListMessages(ctx context.Context, requesterID, gameID uuid.UUID, limit, offset int32) ([]models.ChatMessageResponse, error) {
	queries := s.store.Queries()
	isParticipant, err := queries.IsGameParticipant(ctx, db.IsGameParticipantParams{
		ID:          gameID,
		WhiteUserID: requesterID,
	})
	if err != nil {
		return nil, models.NewAPIError(http.StatusInternalServerError, "chat_list_failed", "failed to validate game participant")
	}
	if !isParticipant {
		return nil, models.NewAPIError(http.StatusForbidden, "not_a_participant", "only participants can view chat")
	}

	rows, err := queries.ListGameChatMessages(ctx, db.ListGameChatMessagesParams{
		GameID: gameID,
		Limit:  limit,
		Offset: offset,
	})
	if err != nil {
		return nil, models.NewAPIError(http.StatusInternalServerError, "chat_list_failed", "failed to list chat messages")
	}

	messages := make([]models.ChatMessageResponse, 0, len(rows))
	for _, row := range rows {
		messages = append(messages, models.ToChatMessageResponse(row))
	}

	return messages, nil
}

func (s *ChatService) EnsureGameExists(ctx context.Context, gameID uuid.UUID) error {
	_, err := s.store.Queries().GetGameByID(ctx, gameID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return models.NewAPIError(http.StatusNotFound, "game_not_found", "game not found")
		}
		return models.NewAPIError(http.StatusInternalServerError, "game_load_failed", "failed to load game")
	}
	return nil
}
