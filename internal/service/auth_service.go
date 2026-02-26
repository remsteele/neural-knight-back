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

	"github.com/remington/neural-knight-back/internal/auth"
	"github.com/remington/neural-knight-back/internal/db"
	"github.com/remington/neural-knight-back/internal/models"
	"github.com/remington/neural-knight-back/internal/repository"
	"github.com/remington/neural-knight-back/internal/util"
)

type AuthService struct {
	store      *repository.Store
	jwtManager *auth.JWTManager
	bcryptCost int
}

func NewAuthService(store *repository.Store, jwtManager *auth.JWTManager, bcryptCost int) *AuthService {
	return &AuthService{
		store:      store,
		jwtManager: jwtManager,
		bcryptCost: bcryptCost,
	}
}

func (s *AuthService) Register(ctx context.Context, req models.RegisterRequest) (models.AuthResponse, error) {
	passwordHash, err := auth.HashPassword(req.Password, s.bcryptCost)
	if err != nil {
		return models.AuthResponse{}, models.NewAPIError(http.StatusInternalServerError, "hash_password_failed", "failed to secure password")
	}

	var (
		createdUser    db.User
		createdProfile db.UserProfile
		createdRating  db.UserRating
		tokens         auth.TokenPair
	)

	err = s.store.ExecTx(ctx, func(qtx *db.Queries) error {
		createdUser, err = qtx.CreateUser(ctx, db.CreateUserParams{
			Username:     strings.TrimSpace(req.Username),
			Email:        strings.ToLower(strings.TrimSpace(req.Email)),
			PasswordHash: passwordHash,
		})
		if err != nil {
			if pgErr, ok := err.(*pgconn.PgError); ok && pgErr.Code == "23505" {
				if strings.Contains(pgErr.ConstraintName, "username") {
					return models.NewAPIError(http.StatusConflict, "username_taken", "username is already in use")
				}
				if strings.Contains(pgErr.ConstraintName, "email") {
					return models.NewAPIError(http.StatusConflict, "email_taken", "email is already in use")
				}
			}
			return fmt.Errorf("create user: %w", err)
		}

		createdProfile, err = qtx.CreateUserProfile(ctx, db.CreateUserProfileParams{
			UserID:      createdUser.ID,
			DisplayName: createdUser.Username,
			Bio:         "",
			CountryCode: "",
			AvatarUrl:   "",
		})
		if err != nil {
			return fmt.Errorf("create profile: %w", err)
		}

		createdRating, err = qtx.CreateUserRating(ctx, createdUser.ID)
		if err != nil {
			return fmt.Errorf("create rating: %w", err)
		}

		tokens, err = s.jwtManager.GenerateTokenPair(createdUser.ID)
		if err != nil {
			return fmt.Errorf("generate token pair: %w", err)
		}

		if _, err = qtx.CreateRefreshToken(ctx, db.CreateRefreshTokenParams{
			TokenID:   tokens.RefreshTokenID,
			UserID:    createdUser.ID,
			TokenHash: util.SHA256Hex(tokens.RefreshToken),
			ExpiresAt: toPGTimestamptz(tokens.RefreshExpiresAt),
		}); err != nil {
			return fmt.Errorf("store refresh token: %w", err)
		}

		return nil
	})
	if err != nil {
		var apiErr *models.APIError
		if errors.As(err, &apiErr) {
			return models.AuthResponse{}, apiErr
		}
		return models.AuthResponse{}, models.NewAPIError(http.StatusInternalServerError, "registration_failed", "failed to register user")
	}

	return models.AuthResponse{
		User:   models.ToUserAccount(createdUser, createdProfile, createdRating),
		Tokens: toTokenPairResponse(tokens),
	}, nil
}

func (s *AuthService) Login(ctx context.Context, req models.LoginRequest) (models.AuthResponse, error) {
	identifier := strings.TrimSpace(req.Identifier)
	identifier = strings.ToLower(identifier)

	queries := s.store.Queries()

	var user db.User
	var err error
	if strings.Contains(identifier, "@") {
		user, err = queries.GetUserByEmail(ctx, identifier)
	} else {
		user, err = queries.GetUserByUsername(ctx, identifier)
	}
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return models.AuthResponse{}, models.NewAPIError(http.StatusUnauthorized, "invalid_credentials", "invalid credentials")
		}
		return models.AuthResponse{}, models.NewAPIError(http.StatusInternalServerError, "login_failed", "failed to login")
	}

	if !user.IsActive {
		return models.AuthResponse{}, models.NewAPIError(http.StatusForbidden, "user_inactive", "account is inactive")
	}

	if err := auth.CheckPassword(req.Password, user.PasswordHash); err != nil {
		return models.AuthResponse{}, models.NewAPIError(http.StatusUnauthorized, "invalid_credentials", "invalid credentials")
	}

	if err := queries.UpdateUserLastLogin(ctx, user.ID); err != nil {
		return models.AuthResponse{}, models.NewAPIError(http.StatusInternalServerError, "login_failed", "failed to update login state")
	}

	tokens, err := s.jwtManager.GenerateTokenPair(user.ID)
	if err != nil {
		return models.AuthResponse{}, models.NewAPIError(http.StatusInternalServerError, "token_issue_failed", "failed to issue tokens")
	}

	if _, err := queries.CreateRefreshToken(ctx, db.CreateRefreshTokenParams{
		TokenID:   tokens.RefreshTokenID,
		UserID:    user.ID,
		TokenHash: util.SHA256Hex(tokens.RefreshToken),
		ExpiresAt: toPGTimestamptz(tokens.RefreshExpiresAt),
	}); err != nil {
		return models.AuthResponse{}, models.NewAPIError(http.StatusInternalServerError, "token_issue_failed", "failed to issue tokens")
	}

	profile, err := queries.GetUserProfile(ctx, user.ID)
	if err != nil {
		return models.AuthResponse{}, models.NewAPIError(http.StatusInternalServerError, "profile_load_failed", "failed to load profile")
	}

	rating, err := queries.GetUserRating(ctx, user.ID)
	if err != nil {
		return models.AuthResponse{}, models.NewAPIError(http.StatusInternalServerError, "rating_load_failed", "failed to load rating")
	}

	user.LastLoginAt = toPGTimestamptz(time.Now().UTC())

	return models.AuthResponse{
		User:   models.ToUserAccount(user, profile, rating),
		Tokens: toTokenPairResponse(tokens),
	}, nil
}

func (s *AuthService) Refresh(ctx context.Context, rawRefreshToken string) (models.AuthResponse, error) {
	claims, err := s.jwtManager.ParseToken(rawRefreshToken)
	if err != nil {
		return models.AuthResponse{}, models.NewAPIError(http.StatusUnauthorized, "invalid_refresh_token", "invalid refresh token")
	}

	if claims.TokenType != auth.TokenTypeRefresh {
		return models.AuthResponse{}, models.NewAPIError(http.StatusUnauthorized, "invalid_refresh_token", "invalid refresh token")
	}

	userID, err := uuid.Parse(claims.UserID)
	if err != nil {
		return models.AuthResponse{}, models.NewAPIError(http.StatusUnauthorized, "invalid_refresh_token", "invalid refresh token")
	}

	if claims.ID == "" {
		return models.AuthResponse{}, models.NewAPIError(http.StatusUnauthorized, "invalid_refresh_token", "invalid refresh token")
	}

	tokenID, err := uuid.Parse(claims.ID)
	if err != nil {
		return models.AuthResponse{}, models.NewAPIError(http.StatusUnauthorized, "invalid_refresh_token", "invalid refresh token")
	}

	queries := s.store.Queries()
	dbToken, err := queries.GetRefreshTokenByID(ctx, tokenID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return models.AuthResponse{}, models.NewAPIError(http.StatusUnauthorized, "refresh_token_not_found", "refresh token was revoked or never existed")
		}
		return models.AuthResponse{}, models.NewAPIError(http.StatusInternalServerError, "refresh_failed", "failed to refresh session")
	}

	if dbToken.Revoked {
		return models.AuthResponse{}, models.NewAPIError(http.StatusUnauthorized, "refresh_token_revoked", "refresh token is revoked")
	}

	if util.TimeFromPG(dbToken.ExpiresAt).Before(time.Now().UTC()) {
		return models.AuthResponse{}, models.NewAPIError(http.StatusUnauthorized, "refresh_token_expired", "refresh token is expired")
	}

	if dbToken.UserID != userID {
		return models.AuthResponse{}, models.NewAPIError(http.StatusUnauthorized, "refresh_token_mismatch", "refresh token user mismatch")
	}

	if dbToken.TokenHash != util.SHA256Hex(rawRefreshToken) {
		return models.AuthResponse{}, models.NewAPIError(http.StatusUnauthorized, "refresh_token_invalid", "refresh token signature mismatch")
	}

	newTokens, err := s.jwtManager.GenerateTokenPair(userID)
	if err != nil {
		return models.AuthResponse{}, models.NewAPIError(http.StatusInternalServerError, "token_issue_failed", "failed to issue tokens")
	}

	err = s.store.ExecTx(ctx, func(qtx *db.Queries) error {
		if err := qtx.RevokeRefreshTokenByID(ctx, tokenID); err != nil {
			return fmt.Errorf("revoke old refresh token: %w", err)
		}

		if _, err := qtx.CreateRefreshToken(ctx, db.CreateRefreshTokenParams{
			TokenID:   newTokens.RefreshTokenID,
			UserID:    userID,
			TokenHash: util.SHA256Hex(newTokens.RefreshToken),
			ExpiresAt: toPGTimestamptz(newTokens.RefreshExpiresAt),
		}); err != nil {
			return fmt.Errorf("create new refresh token: %w", err)
		}

		return nil
	})
	if err != nil {
		return models.AuthResponse{}, models.NewAPIError(http.StatusInternalServerError, "refresh_failed", "failed to refresh session")
	}

	user, err := queries.GetUserByID(ctx, userID)
	if err != nil {
		return models.AuthResponse{}, models.NewAPIError(http.StatusInternalServerError, "refresh_failed", "failed to load user")
	}
	profile, err := queries.GetUserProfile(ctx, userID)
	if err != nil {
		return models.AuthResponse{}, models.NewAPIError(http.StatusInternalServerError, "refresh_failed", "failed to load profile")
	}
	rating, err := queries.GetUserRating(ctx, userID)
	if err != nil {
		return models.AuthResponse{}, models.NewAPIError(http.StatusInternalServerError, "refresh_failed", "failed to load rating")
	}

	return models.AuthResponse{
		User:   models.ToUserAccount(user, profile, rating),
		Tokens: toTokenPairResponse(newTokens),
	}, nil
}

func (s *AuthService) Logout(ctx context.Context, rawRefreshToken string) error {
	claims, err := s.jwtManager.ParseToken(rawRefreshToken)
	if err != nil {
		return models.NewAPIError(http.StatusUnauthorized, "invalid_refresh_token", "invalid refresh token")
	}
	if claims.TokenType != auth.TokenTypeRefresh || claims.ID == "" {
		return models.NewAPIError(http.StatusUnauthorized, "invalid_refresh_token", "invalid refresh token")
	}

	tokenID, err := uuid.Parse(claims.ID)
	if err != nil {
		return models.NewAPIError(http.StatusUnauthorized, "invalid_refresh_token", "invalid refresh token")
	}

	if err := s.store.Queries().RevokeRefreshTokenByID(ctx, tokenID); err != nil {
		return models.NewAPIError(http.StatusInternalServerError, "logout_failed", "failed to revoke session")
	}

	return nil
}

func (s *AuthService) LogoutAll(ctx context.Context, userID uuid.UUID) error {
	if err := s.store.Queries().RevokeAllRefreshTokensForUser(ctx, userID); err != nil {
		return models.NewAPIError(http.StatusInternalServerError, "logout_all_failed", "failed to revoke sessions")
	}
	return nil
}

func (s *AuthService) Me(ctx context.Context, userID uuid.UUID) (models.UserAccount, error) {
	queries := s.store.Queries()
	user, err := queries.GetUserByID(ctx, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return models.UserAccount{}, models.NewAPIError(http.StatusNotFound, "user_not_found", "user not found")
		}
		return models.UserAccount{}, models.NewAPIError(http.StatusInternalServerError, "user_load_failed", "failed to load user")
	}

	profile, err := queries.GetUserProfile(ctx, userID)
	if err != nil {
		return models.UserAccount{}, models.NewAPIError(http.StatusInternalServerError, "profile_load_failed", "failed to load profile")
	}

	rating, err := queries.GetUserRating(ctx, userID)
	if err != nil {
		return models.UserAccount{}, models.NewAPIError(http.StatusInternalServerError, "rating_load_failed", "failed to load rating")
	}

	return models.ToUserAccount(user, profile, rating), nil
}

func toTokenPairResponse(tokens auth.TokenPair) models.TokenPairResponse {
	now := time.Now().UTC()
	accessSeconds := int64(tokens.AccessExpiresAt.Sub(now).Seconds())
	refreshSeconds := int64(tokens.RefreshExpiresAt.Sub(now).Seconds())
	if accessSeconds < 0 {
		accessSeconds = 0
	}
	if refreshSeconds < 0 {
		refreshSeconds = 0
	}

	return models.TokenPairResponse{
		TokenType:        "Bearer",
		AccessToken:      tokens.AccessToken,
		RefreshToken:     tokens.RefreshToken,
		AccessExpiresIn:  accessSeconds,
		RefreshExpiresIn: refreshSeconds,
	}
}

func toPGTimestamptz(value time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: value.UTC(), Valid: true}
}
