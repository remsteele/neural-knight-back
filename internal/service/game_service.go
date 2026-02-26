package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/notnil/chess"

	"github.com/remington/neural-knight-back/internal/db"
	"github.com/remington/neural-knight-back/internal/models"
	"github.com/remington/neural-knight-back/internal/repository"
)

type GameService struct {
	store     *repository.Store
	validator *ChessValidator
}

func NewGameService(store *repository.Store, validator *ChessValidator) *GameService {
	return &GameService{
		store:     store,
		validator: validator,
	}
}

func (s *GameService) CreateGame(ctx context.Context, requesterID uuid.UUID, req models.CreateGameRequest) (models.GameResponse, error) {
	opponentID, err := uuid.Parse(req.OpponentID)
	if err != nil {
		return models.GameResponse{}, models.NewAPIError(http.StatusBadRequest, "invalid_opponent", "invalid opponent id")
	}
	if opponentID == requesterID {
		return models.GameResponse{}, models.NewAPIError(http.StatusBadRequest, "invalid_opponent", "cannot play against yourself")
	}

	initialFEN := normalizedInitialFEN(req.InitialFEN)
	if err := s.validator.ValidateInitialFEN(initialFEN); err != nil {
		return models.GameResponse{}, models.NewAPIError(http.StatusBadRequest, "invalid_initial_fen", err.Error())
	}

	isRated := true
	if req.IsRated != nil {
		isRated = *req.IsRated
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

	game, err := queries.CreateGame(ctx, db.CreateGameParams{
		WhiteUserID:    requesterID,
		BlackUserID:    opponentID,
		TimeControl:    strings.TrimSpace(req.TimeControl),
		OpeningName:    strings.TrimSpace(req.OpeningName),
		InitialFen:     initialFEN,
		IsRated:        isRated,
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

func (s *GameService) ListMoves(ctx context.Context, requesterID, gameID uuid.UUID) ([]models.GameMoveResponse, error) {
	queries := s.store.Queries()
	game, err := queries.GetGameByID(ctx, gameID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, models.NewAPIError(http.StatusNotFound, "game_not_found", "game not found")
		}
		return nil, models.NewAPIError(http.StatusInternalServerError, "game_load_failed", "failed to load game")
	}

	if game.WhiteUserID != requesterID && game.BlackUserID != requesterID {
		return nil, models.NewAPIError(http.StatusForbidden, "not_a_participant", "only participants can view moves")
	}

	moves, err := queries.ListGameMoves(ctx, gameID)
	if err != nil {
		return nil, models.NewAPIError(http.StatusInternalServerError, "moves_load_failed", "failed to load game moves")
	}

	responses := make([]models.GameMoveResponse, 0, len(moves))
	for _, move := range moves {
		responses = append(responses, models.ToGameMoveResponse(move))
	}
	return responses, nil
}

func (s *GameService) MakeMove(ctx context.Context, requesterID, gameID uuid.UUID, rawMove string) (models.MakeMoveResponse, error) {
	var (
		moveRow      db.GameMove
		updatedGame  db.Game
		autoFinished bool
	)

	err := s.store.ExecTx(ctx, func(qtx *db.Queries) error {
		game, err := qtx.GetGameByIDForUpdate(ctx, gameID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return models.NewAPIError(http.StatusNotFound, "game_not_found", "game not found")
			}
			return fmt.Errorf("get game: %w", err)
		}

		if game.WhiteUserID != requesterID && game.BlackUserID != requesterID {
			return models.NewAPIError(http.StatusForbidden, "not_a_participant", "only participants can make moves")
		}
		if game.Status != "in_progress" && game.Status != "pending" {
			return models.NewAPIError(http.StatusConflict, "invalid_game_state", "game is not active")
		}

		storedMoves, err := qtx.ListGameMoves(ctx, gameID)
		if err != nil {
			return fmt.Errorf("list game moves: %w", err)
		}

		engineGame, err := s.validator.RebuildGame(game.InitialFen, storedMoves)
		if err != nil {
			return models.NewAPIError(http.StatusInternalServerError, "game_state_corrupt", "stored game state is invalid")
		}

		expectedPlayerID := game.WhiteUserID
		if engineGame.Position().Turn() == chess.Black {
			expectedPlayerID = game.BlackUserID
		}
		if expectedPlayerID != requesterID {
			return models.NewAPIError(http.StatusConflict, "wrong_turn", "it is not your turn")
		}

		appliedMove, err := s.validator.ApplyMove(engineGame, rawMove)
		if err != nil {
			return models.NewAPIError(http.StatusBadRequest, "invalid_move", err.Error())
		}

		moveRow, err = qtx.CreateGameMove(ctx, db.CreateGameMoveParams{
			GameID:       game.ID,
			Ply:          int32(len(storedMoves) + 1),
			PlayerUserID: requesterID,
			MoveUci:      appliedMove.MoveUCI,
			MoveSan:      appliedMove.MoveSAN,
			FenAfter:     appliedMove.FEN,
		})
		if err != nil {
			return fmt.Errorf("create game move: %w", err)
		}

		if appliedMove.Outcome != chess.NoOutcome {
			result, err := outcomeToResult(appliedMove.Outcome)
			if err != nil {
				return models.NewAPIError(http.StatusInternalServerError, "invalid_outcome", "game ended with unsupported outcome")
			}

			updatedGame, err = s.finishGameTx(ctx, qtx, game, result, appliedMove.FEN, appliedMove.PGN)
			if err != nil {
				return err
			}
			autoFinished = true
			return nil
		}

		updatedGame, err = qtx.UpdateGamePosition(ctx, db.UpdateGamePositionParams{
			ID:       game.ID,
			FinalFen: appliedMove.FEN,
			Pgn:      appliedMove.PGN,
		})
		if err != nil {
			return fmt.Errorf("update game position: %w", err)
		}

		return nil
	})
	if err != nil {
		var apiErr *models.APIError
		if errors.As(err, &apiErr) {
			return models.MakeMoveResponse{}, apiErr
		}
		return models.MakeMoveResponse{}, models.NewAPIError(http.StatusInternalServerError, "move_failed", "failed to apply move")
	}

	return models.MakeMoveResponse{
		Game:         models.ToGameResponse(updatedGame),
		Move:         models.ToGameMoveResponse(moveRow),
		AutoFinished: autoFinished,
	}, nil
}

func (s *GameService) FinishGame(ctx context.Context, requesterID, gameID uuid.UUID, req models.FinishGameRequest) (models.GameResponse, error) {
	var finishedGame db.Game

	err := s.store.ExecTx(ctx, func(qtx *db.Queries) error {
		game, err := qtx.GetGameByIDForUpdate(ctx, gameID)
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

		storedMoves, err := qtx.ListGameMoves(ctx, gameID)
		if err != nil {
			return fmt.Errorf("list game moves: %w", err)
		}

		engineGame, err := s.validator.RebuildGame(game.InitialFen, storedMoves)
		if err != nil {
			return models.NewAPIError(http.StatusInternalServerError, "game_state_corrupt", "stored game state is invalid")
		}

		calculatedFEN := engineGame.Position().String()
		calculatedPGN := strings.TrimSpace(engineGame.String())

		if req.FinalFEN != "" && strings.TrimSpace(req.FinalFEN) != calculatedFEN {
			return models.NewAPIError(http.StatusBadRequest, "final_fen_mismatch", "provided final FEN does not match validated game state")
		}

		if req.PGN != "" {
			validatedFEN, err := s.validator.ValidatePGN(game.InitialFen, req.PGN)
			if err != nil {
				return models.NewAPIError(http.StatusBadRequest, "invalid_pgn", err.Error())
			}
			if validatedFEN != calculatedFEN {
				return models.NewAPIError(http.StatusBadRequest, "pgn_mismatch", "provided PGN does not match validated game state")
			}
		}

		if engineGame.Outcome() != chess.NoOutcome {
			autoResult, err := outcomeToResult(engineGame.Outcome())
			if err == nil && autoResult != req.Result {
				return models.NewAPIError(http.StatusBadRequest, "result_mismatch", "provided result does not match board outcome")
			}
		}

		finishedGame, err = s.finishGameTx(ctx, qtx, game, req.Result, calculatedFEN, calculatedPGN)
		if err != nil {
			return err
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
		game, err := qtx.GetGameByIDForUpdate(ctx, gameID)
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

func (s *GameService) finishGameTx(ctx context.Context, qtx *db.Queries, game db.Game, result, finalFEN, pgn string) (db.Game, error) {
	whiteRating, err := qtx.GetUserRating(ctx, game.WhiteUserID)
	if err != nil {
		return db.Game{}, fmt.Errorf("get white rating: %w", err)
	}
	blackRating, err := qtx.GetUserRating(ctx, game.BlackUserID)
	if err != nil {
		return db.Game{}, fmt.Errorf("get black rating: %w", err)
	}

	newWhite := whiteRating.Rating
	newBlack := blackRating.Rating
	deltaWhite := int32(0)
	deltaBlack := int32(0)

	if game.IsRated {
		newWhite, newBlack, deltaWhite, deltaBlack, err = CalculateElo(whiteRating.Rating, blackRating.Rating, result)
		if err != nil {
			return db.Game{}, models.NewAPIError(http.StatusBadRequest, "invalid_result", "result must be white_win, black_win, or draw")
		}
	}

	finishedGame, err := qtx.FinishGame(ctx, db.FinishGameParams{
		ID:            game.ID,
		Result:        result,
		FinalFen:      finalFEN,
		Pgn:           pgn,
		WhiteEloAfter: newWhite,
		BlackEloAfter: newBlack,
		WhiteEloDelta: deltaWhite,
		BlackEloDelta: deltaBlack,
	})
	if err != nil {
		return db.Game{}, fmt.Errorf("finish game: %w", err)
	}

	if !game.IsRated {
		return finishedGame, nil
	}

	whiteWins, whiteLosses, whiteDraws := whiteRating.Wins, whiteRating.Losses, whiteRating.Draws
	blackWins, blackLosses, blackDraws := blackRating.Wins, blackRating.Losses, blackRating.Draws

	switch result {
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
		return db.Game{}, fmt.Errorf("update white rating: %w", err)
	}

	if _, err := qtx.UpdateUserRating(ctx, db.UpdateUserRatingParams{
		UserID:      game.BlackUserID,
		Rating:      newBlack,
		GamesPlayed: blackRating.GamesPlayed + 1,
		Wins:        blackWins,
		Losses:      blackLosses,
		Draws:       blackDraws,
	}); err != nil {
		return db.Game{}, fmt.Errorf("update black rating: %w", err)
	}

	return finishedGame, nil
}

func outcomeToResult(outcome chess.Outcome) (string, error) {
	switch outcome {
	case chess.WhiteWon:
		return "white_win", nil
	case chess.BlackWon:
		return "black_win", nil
	case chess.Draw:
		return "draw", nil
	default:
		return "", fmt.Errorf("unsupported outcome: %s", outcome)
	}
}
