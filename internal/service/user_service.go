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

type UserService struct {
	store *repository.Store
}

func NewUserService(store *repository.Store) *UserService {
	return &UserService{store: store}
}

func (s *UserService) GetByID(ctx context.Context, userID uuid.UUID) (models.UserAccount, error) {
	queries := s.store.Queries()
	user, err := queries.GetUserByID(ctx, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return models.UserAccount{}, models.NewAPIError(http.StatusNotFound, "user_not_found", "user not found")
		}
		return models.UserAccount{}, models.NewAPIError(http.StatusInternalServerError, "user_load_failed", "failed to load user")
	}

	profile, err := queries.GetUserProfile(ctx, user.ID)
	if err != nil {
		return models.UserAccount{}, models.NewAPIError(http.StatusInternalServerError, "profile_load_failed", "failed to load profile")
	}

	rating, err := queries.GetUserRating(ctx, user.ID)
	if err != nil {
		return models.UserAccount{}, models.NewAPIError(http.StatusInternalServerError, "rating_load_failed", "failed to load rating")
	}

	return models.ToUserAccount(user, profile, rating), nil
}

func (s *UserService) UpdateProfile(ctx context.Context, userID uuid.UUID, req models.UpdateMyProfileRequest) (models.UserAccount, error) {
	queries := s.store.Queries()
	currentProfile, err := queries.GetUserProfile(ctx, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return models.UserAccount{}, models.NewAPIError(http.StatusNotFound, "profile_not_found", "profile not found")
		}
		return models.UserAccount{}, models.NewAPIError(http.StatusInternalServerError, "profile_load_failed", "failed to load profile")
	}

	if req.DisplayName != "" {
		currentProfile.DisplayName = strings.TrimSpace(req.DisplayName)
	}
	if req.Bio != "" {
		currentProfile.Bio = req.Bio
	}
	if req.CountryCode != "" {
		currentProfile.CountryCode = strings.ToUpper(strings.TrimSpace(req.CountryCode))
	}
	if req.AvatarURL != "" {
		currentProfile.AvatarUrl = strings.TrimSpace(req.AvatarURL)
	}

	profile, err := queries.UpdateUserProfile(ctx, db.UpdateUserProfileParams{
		UserID:      userID,
		DisplayName: currentProfile.DisplayName,
		Bio:         currentProfile.Bio,
		CountryCode: currentProfile.CountryCode,
		AvatarUrl:   currentProfile.AvatarUrl,
	})
	if err != nil {
		return models.UserAccount{}, models.NewAPIError(http.StatusInternalServerError, "profile_update_failed", "failed to update profile")
	}

	user, err := queries.GetUserByID(ctx, userID)
	if err != nil {
		return models.UserAccount{}, models.NewAPIError(http.StatusInternalServerError, "user_load_failed", "failed to load user")
	}

	rating, err := queries.GetUserRating(ctx, userID)
	if err != nil {
		return models.UserAccount{}, models.NewAPIError(http.StatusInternalServerError, "rating_load_failed", "failed to load rating")
	}

	return models.ToUserAccount(user, profile, rating), nil
}

func (s *UserService) Leaderboard(ctx context.Context, limit, offset int32) ([]models.LeaderboardEntry, error) {
	rows, err := s.store.Queries().ListLeaderboard(ctx, db.ListLeaderboardParams{Limit: limit, Offset: offset})
	if err != nil {
		return nil, models.NewAPIError(http.StatusInternalServerError, "leaderboard_failed", "failed to load leaderboard")
	}

	entries := make([]models.LeaderboardEntry, 0, len(rows))
	for i, row := range rows {
		entries = append(entries, models.LeaderboardEntry{
			Rank:        int(offset) + i + 1,
			UserID:      row.ID,
			Username:    row.Username,
			DisplayName: row.DisplayName,
			AvatarURL:   row.AvatarUrl,
			Rating:      row.Rating,
			GamesPlayed: row.GamesPlayed,
			Wins:        row.Wins,
			Losses:      row.Losses,
			Draws:       row.Draws,
		})
	}

	return entries, nil
}
