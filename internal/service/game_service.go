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

type GameService struct {
	store *repository.Store
}

func NewGameService(store *repository.Store) *GameService {
	return &GameService{store: store}
}

func (s *GameService) CreateGame(ctx context.Context, requesterID uuid.UUID, req models.CreateGameRequest) (models.GameResponse, error) {
	opponentID, err := uuid.Parse(req.OpponentID)
	if err != nil {
		return models.GameResponse{}, models.NewAPIError(http.StatusBadRequest, "invalid_opponent", "invalid opponent id")
	}
	if opponentID == requesterID {
		return models.GameResponse{}, models.NewAPIError(http.StatusBadRequest, "invalid_opponent", "cannot play against yourself")
	}

	queries := s.store.Queries()

	if _, err := queries.GetUserByID(ctx, opponentID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return models.GameResponse{}, models.NewAPIError(http.StatusNotFound, "opponent_not_found", "opponent not found")
		}
		return models.GameResponse{}, models.NewAPIError(http.StatusInternalServerError, "game_create_failed", "failed to create game")
	}

	requesterRating, err := queries.GetUserRating(ctx, requesterID)
	if err != nil {
		return models.GameResponse{}, models.NewAPIError(http.StatusInternalServerError, "game_create_failed", "failed to read requester rating")
	}
	opponentRating, err := queries.GetUserRating(ctx, opponentID)
	if err != nil {
		return models.GameResponse{}, models.NewAPIError(http.StatusInternalServerError, "game_create_failed", "failed to read opponent rating")
	}

	initialFen := strings.TrimSpace(req.InitialFEN)
	if initialFen == "" {
		initialFen = "startpos"
	}

	game, err := queries.CreateGame(ctx, db.CreateGameParams{
		WhiteUserID:    requesterID,
		BlackUserID:    opponentID,
		TimeControl:    strings.TrimSpace(req.TimeControl),
		OpeningName:    strings.TrimSpace(req.OpeningName),
		InitialFen:     initialFen,
		WhiteEloBefore: requesterRating.Rating,
		BlackEloBefore: opponentRating.Rating,
	})
	if err != nil {
		return models.GameResponse{}, models.NewAPIError(http.StatusInternalServerError, "game_create_failed", "failed to create game")
	}

	return models.ToGameResponse(game), nil
}

func (s *GameService) GetGame(ctx context.Context, requesterID, gameID uuid.UUID) (models.GameResponse, error) {
	game, err := s.store.Queries().GetGameByID(ctx, gameID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return models.GameResponse{}, models.NewAPIError(http.StatusNotFound, "game_not_found", "game not found")
		}
		return models.GameResponse{}, models.NewAPIError(http.StatusInternalServerError, "game_load_failed", "failed to load game")
	}

	if game.WhiteUserID != requesterID && game.BlackUserID != requesterID {
		return models.GameResponse{}, models.NewAPIError(http.StatusForbidden, "not_a_participant", "only participants can access this game")
	}

	return models.ToGameResponse(game), nil
}

func (s *GameService) ListGames(ctx context.Context, requesterID uuid.UUID, limit, offset int32, status, result string) ([]models.GameResponse, error) {
	queries := s.store.Queries()
	var (
		games []db.Game
		err   error
	)

	switch {
	case result != "":
		games, err = queries.GetGameHistoryByResult(ctx, db.GetGameHistoryByResultParams{
			WhiteUserID: requesterID,
			Result:      result,
			Limit:       limit,
			Offset:      offset,
		})
	case status == "active":
		games, err = queries.ListActiveGamesForUser(ctx, db.ListActiveGamesForUserParams{
			WhiteUserID: requesterID,
			Limit:       limit,
			Offset:      offset,
		})
	default:
		games, err = queries.ListGamesForUser(ctx, db.ListGamesForUserParams{
			WhiteUserID: requesterID,
			Limit:       limit,
			Offset:      offset,
		})
	}
	if err != nil {
		return nil, models.NewAPIError(http.StatusInternalServerError, "games_load_failed", "failed to load games")
	}

	responses := make([]models.GameResponse, 0, len(games))
	for _, game := range games {
		if status == "finished" && game.Status != "finished" {
			continue
		}
		if status == "aborted" && game.Status != "aborted" {
			continue
		}
		responses = append(responses, models.ToGameResponse(game))
	}

	return responses, nil
}

func (s *GameService) FinishGame(ctx context.Context, requesterID, gameID uuid.UUID, req models.FinishGameRequest) (models.GameResponse, error) {
	var finishedGame db.Game

	err := s.store.ExecTx(ctx, func(qtx *db.Queries) error {
		game, err := qtx.GetGameByID(ctx, gameID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return models.NewAPIError(http.StatusNotFound, "game_not_found", "game not found")
			}
			return fmt.Errorf("get game: %w", err)
		}

		if game.WhiteUserID != requesterID && game.BlackUserID != requesterID {
			return models.NewAPIError(http.StatusForbidden, "not_a_participant", "only participants can finish this game")
		}
		if game.Status != "in_progress" && game.Status != "pending" {
			return models.NewAPIError(http.StatusConflict, "invalid_game_state", "game is already finished")
		}

		whiteRating, err := qtx.GetUserRating(ctx, game.WhiteUserID)
		if err != nil {
			return fmt.Errorf("get white rating: %w", err)
		}
		blackRating, err := qtx.GetUserRating(ctx, game.BlackUserID)
		if err != nil {
			return fmt.Errorf("get black rating: %w", err)
		}

		newWhite, newBlack, deltaWhite, deltaBlack, err := CalculateElo(whiteRating.Rating, blackRating.Rating, req.Result)
		if err != nil {
			return models.NewAPIError(http.StatusBadRequest, "invalid_result", "result must be white_win, black_win, or draw")
		}

		finalFen := strings.TrimSpace(req.FinalFEN)
		pgn := strings.TrimSpace(req.PGN)

		finishedGame, err = qtx.FinishGame(ctx, db.FinishGameParams{
			ID:            game.ID,
			Result:        req.Result,
			FinalFen:      finalFen,
			Pgn:           pgn,
			WhiteEloAfter: newWhite,
			BlackEloAfter: newBlack,
			WhiteEloDelta: deltaWhite,
			BlackEloDelta: deltaBlack,
		})
		if err != nil {
			return fmt.Errorf("finish game: %w", err)
		}

		whiteWins, whiteLosses, whiteDraws := whiteRating.Wins, whiteRating.Losses, whiteRating.Draws
		blackWins, blackLosses, blackDraws := blackRating.Wins, blackRating.Losses, blackRating.Draws

		switch req.Result {
		case "white_win":
			whiteWins++
			blackLosses++
		case "black_win":
			blackWins++
			whiteLosses++
		case "draw":
			whiteDraws++
			blackDraws++
		}

		if _, err := qtx.UpdateUserRating(ctx, db.UpdateUserRatingParams{
			UserID:      game.WhiteUserID,
			Rating:      newWhite,
			GamesPlayed: whiteRating.GamesPlayed + 1,
			Wins:        whiteWins,
			Losses:      whiteLosses,
			Draws:       whiteDraws,
		}); err != nil {
			return fmt.Errorf("update white rating: %w", err)
		}

		if _, err := qtx.UpdateUserRating(ctx, db.UpdateUserRatingParams{
			UserID:      game.BlackUserID,
			Rating:      newBlack,
			GamesPlayed: blackRating.GamesPlayed + 1,
			Wins:        blackWins,
			Losses:      blackLosses,
			Draws:       blackDraws,
		}); err != nil {
			return fmt.Errorf("update black rating: %w", err)
		}

		return nil
	})
	if err != nil {
		var apiErr *models.APIError
		if errors.As(err, &apiErr) {
			return models.GameResponse{}, apiErr
		}
		return models.GameResponse{}, models.NewAPIError(http.StatusInternalServerError, "game_finish_failed", "failed to finish game")
	}

	return models.ToGameResponse(finishedGame), nil
}

func (s *GameService) AbortGame(ctx context.Context, requesterID, gameID uuid.UUID) (models.GameResponse, error) {
	var abortedGame db.Game
	err := s.store.ExecTx(ctx, func(qtx *db.Queries) error {
		game, err := qtx.GetGameByID(ctx, gameID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return models.NewAPIError(http.StatusNotFound, "game_not_found", "game not found")
			}
			return fmt.Errorf("get game: %w", err)
		}
		if game.WhiteUserID != requesterID && game.BlackUserID != requesterID {
			return models.NewAPIError(http.StatusForbidden, "not_a_participant", "only participants can abort this game")
		}
		if game.Status == "finished" {
			return models.NewAPIError(http.StatusConflict, "invalid_game_state", "cannot abort a finished game")
		}

		abortedGame, err = qtx.AbortGame(ctx, gameID)
		if err != nil {
			return fmt.Errorf("abort game: %w", err)
		}
		return nil
	})
	if err != nil {
		var apiErr *models.APIError
		if errors.As(err, &apiErr) {
			return models.GameResponse{}, apiErr
		}
		return models.GameResponse{}, models.NewAPIError(http.StatusInternalServerError, "game_abort_failed", "failed to abort game")
	}

	return models.ToGameResponse(abortedGame), nil
}
