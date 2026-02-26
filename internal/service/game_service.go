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
	"github.com/notnil/chess"

	"github.com/remington/neural-knight-back/internal/db"
	"github.com/remington/neural-knight-back/internal/models"
	"github.com/remington/neural-knight-back/internal/repository"
	"github.com/remington/neural-knight-back/internal/util"
)

const (
	maxGameSyncWaitMs = 15000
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

	timeControl, err := ParseTimeControl(req.TimeControl)
	if err != nil {
		return models.GameResponse{}, models.NewAPIError(http.StatusBadRequest, "invalid_time_control", err.Error())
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
		WhiteUserID:     requesterID,
		BlackUserID:     opponentID,
		TimeControl:     timeControl.Canonical,
		OpeningName:     strings.TrimSpace(req.OpeningName),
		InitialFen:      initialFEN,
		IsRated:         isRated,
		WhiteEloBefore:  requesterRating.Rating,
		BlackEloBefore:  opponentRating.Rating,
		WhiteTimeLeftMs: timeControl.BaseMs,
		BlackTimeLeftMs: timeControl.BaseMs,
		IncrementMs:     timeControl.IncrementMs,
	})
	if err != nil {
		return models.GameResponse{}, models.NewAPIError(http.StatusInternalServerError, "game_create_failed", "failed to create game")
	}

	response := models.ToGameResponse(game)
	playerCache := make(map[uuid.UUID]*models.GamePlayerResponse, 2)
	s.enrichGamePlayers(ctx, &response, playerCache)
	return response, nil
}

func (s *GameService) GetGame(ctx context.Context, requesterID, gameID uuid.UUID) (models.GameResponse, error) {
	state, err := s.GetGameState(ctx, requesterID, gameID)
	if err != nil {
		return models.GameResponse{}, err
	}

	return state.Game, nil
}

func (s *GameService) GetGameState(ctx context.Context, requesterID, gameID uuid.UUID) (models.GameStateResponse, error) {
	var state models.GameStateResponse
	err := s.store.ExecTx(ctx, func(qtx *db.Queries) error {
		now := time.Now().UTC()
		game, moves, err := s.loadAndMaybeFinalizeGameTx(ctx, qtx, requesterID, gameID, now)
		if err != nil {
			return err
		}

		state, err = s.buildGameState(ctx, game, requesterID, moves, now)
		if err != nil {
			return err
		}

		return nil
	})
	if err != nil {
		var apiErr *models.APIError
		if errors.As(err, &apiErr) {
			return models.GameStateResponse{}, apiErr
		}
		return models.GameStateResponse{}, models.NewAPIError(http.StatusInternalServerError, "game_state_failed", "failed to build game state")
	}

	return state, nil
}

func (s *GameService) SyncGame(ctx context.Context, requesterID, gameID uuid.UUID, sincePly int32, waitMs int) (models.GameSyncResponse, error) {
	if sincePly < 0 {
		return models.GameSyncResponse{}, models.NewAPIError(http.StatusBadRequest, "invalid_since_ply", "since_ply cannot be negative")
	}
	if waitMs < 0 || waitMs > maxGameSyncWaitMs {
		return models.GameSyncResponse{}, models.NewAPIError(http.StatusBadRequest, "invalid_wait_ms", fmt.Sprintf("wait_ms must be between 0 and %d", maxGameSyncWaitMs))
	}

	deadline := time.Now().UTC().Add(time.Duration(waitMs) * time.Millisecond)

	for {
		state, moveUpdates, latestPly, err := s.loadGameSyncSnapshot(ctx, requesterID, gameID, sincePly)
		if err != nil {
			return models.GameSyncResponse{}, err
		}

		hasUpdates := latestPly > sincePly || !isActiveGameStatus(state.Game.Status) || state.TimeoutBy != ""
		if hasUpdates || waitMs == 0 || time.Now().UTC().After(deadline) {
			return models.GameSyncResponse{
				State:      state,
				SincePly:   sincePly,
				LatestPly:  latestPly,
				HasUpdates: hasUpdates,
				Moves:      moveUpdates,
			}, nil
		}

		select {
		case <-ctx.Done():
			return models.GameSyncResponse{}, ctx.Err()
		case <-time.After(250 * time.Millisecond):
		}
	}
}

func (s *GameService) ListGames(ctx context.Context, requesterID uuid.UUID, limit, offset int32, status, result string) ([]models.GameResponse, error) {
	if err := s.settleTimedOutGamesForUser(ctx, requesterID); err != nil {
		var apiErr *models.APIError
		if errors.As(err, &apiErr) {
			return nil, apiErr
		}
		return nil, models.NewAPIError(http.StatusInternalServerError, "games_load_failed", "failed to update game state")
	}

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
	playerCache := make(map[uuid.UUID]*models.GamePlayerResponse, len(games)*2)
	for _, game := range games {
		if status == "finished" && game.Status != "finished" {
			continue
		}
		if status == "aborted" && game.Status != "aborted" {
			continue
		}
		response := models.ToGameResponse(game)
		s.enrichGamePlayers(ctx, &response, playerCache)
		responses = append(responses, response)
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

	if err := ensureGameParticipant(game, requesterID); err != nil {
		return nil, err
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

		if err := ensureGameParticipant(game, requesterID); err != nil {
			return err
		}
		if !isActiveGameStatus(game.Status) {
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

		turn := engineGame.Position().Turn()
		expectedPlayerID := game.WhiteUserID
		if turn == chess.Black {
			expectedPlayerID = game.BlackUserID
		}
		if expectedPlayerID != requesterID {
			return models.NewAPIError(http.StatusConflict, "wrong_turn", "it is not your turn")
		}

		now := time.Now().UTC()
		whiteTimeLeft, blackTimeLeft, timeoutBy := currentClockState(game, turn, now)
		if timeoutBy != "" {
			result, err := timeoutResult(timeoutBy)
			if err != nil {
				return err
			}

			updatedGame, err = s.finishGameTx(
				ctx,
				qtx,
				game,
				result,
				engineGame.Position().String(),
				strings.TrimSpace(engineGame.String()),
				whiteTimeLeft,
				blackTimeLeft,
			)
			if err != nil {
				return err
			}
			autoFinished = true
			return models.NewAPIError(http.StatusConflict, "time_expired", "your clock has expired")
		}

		appliedMove, err := s.validator.ApplyMove(engineGame, rawMove)
		if err != nil {
			return models.NewAPIError(http.StatusBadRequest, "invalid_move", err.Error())
		}

		if turn == chess.White {
			whiteTimeLeft += int64(game.IncrementMs)
		} else {
			blackTimeLeft += int64(game.IncrementMs)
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

			updatedGame, err = s.finishGameTx(ctx, qtx, game, result, appliedMove.FEN, appliedMove.PGN, whiteTimeLeft, blackTimeLeft)
			if err != nil {
				return err
			}
			autoFinished = true
			return nil
		}

		updatedGame, err = qtx.UpdateGamePositionAndClock(ctx, db.UpdateGamePositionAndClockParams{
			ID:              game.ID,
			FinalFen:        appliedMove.FEN,
			Pgn:             appliedMove.PGN,
			WhiteTimeLeftMs: whiteTimeLeft,
			BlackTimeLeftMs: blackTimeLeft,
			TurnStartedAt:   toPGTimestamptz(now),
		})
		if err != nil {
			return fmt.Errorf("update game position and clock: %w", err)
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

	gameResponse := models.ToGameResponse(updatedGame)
	playerCache := make(map[uuid.UUID]*models.GamePlayerResponse, 2)
	s.enrichGamePlayers(ctx, &gameResponse, playerCache)

	return models.MakeMoveResponse{
		Game:         gameResponse,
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

		if err := ensureGameParticipant(game, requesterID); err != nil {
			return err
		}
		if !isActiveGameStatus(game.Status) {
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

		whiteTimeLeft, blackTimeLeft, timeoutBy := currentClockState(game, engineGame.Position().Turn(), time.Now().UTC())
		if timeoutBy != "" {
			forcedResult, err := timeoutResult(timeoutBy)
			if err != nil {
				return err
			}
			if req.Result != forcedResult {
				return models.NewAPIError(http.StatusBadRequest, "result_mismatch", "provided result does not match timeout outcome")
			}
		}

		finishedGame, err = s.finishGameTx(ctx, qtx, game, req.Result, calculatedFEN, calculatedPGN, whiteTimeLeft, blackTimeLeft)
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

	response := models.ToGameResponse(finishedGame)
	playerCache := make(map[uuid.UUID]*models.GamePlayerResponse, 2)
	s.enrichGamePlayers(ctx, &response, playerCache)
	return response, nil
}

func (s *GameService) ResignGame(ctx context.Context, requesterID, gameID uuid.UUID) (models.GameResponse, error) {
	var finishedGame db.Game

	err := s.store.ExecTx(ctx, func(qtx *db.Queries) error {
		game, err := qtx.GetGameByIDForUpdate(ctx, gameID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return models.NewAPIError(http.StatusNotFound, "game_not_found", "game not found")
			}
			return fmt.Errorf("get game: %w", err)
		}

		if err := ensureGameParticipant(game, requesterID); err != nil {
			return err
		}
		if !isActiveGameStatus(game.Status) {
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

		whiteTimeLeft, blackTimeLeft, _ := currentClockState(game, engineGame.Position().Turn(), time.Now().UTC())

		result := "white_win"
		if requesterID == game.WhiteUserID {
			result = "black_win"
		}

		finishedGame, err = s.finishGameTx(
			ctx,
			qtx,
			game,
			result,
			engineGame.Position().String(),
			strings.TrimSpace(engineGame.String()),
			whiteTimeLeft,
			blackTimeLeft,
		)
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
		return models.GameResponse{}, models.NewAPIError(http.StatusInternalServerError, "game_resign_failed", "failed to resign game")
	}

	response := models.ToGameResponse(finishedGame)
	playerCache := make(map[uuid.UUID]*models.GamePlayerResponse, 2)
	s.enrichGamePlayers(ctx, &response, playerCache)
	return response, nil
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
		if err := ensureGameParticipant(game, requesterID); err != nil {
			return err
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

	response := models.ToGameResponse(abortedGame)
	playerCache := make(map[uuid.UUID]*models.GamePlayerResponse, 2)
	s.enrichGamePlayers(ctx, &response, playerCache)
	return response, nil
}

func (s *GameService) loadGameSyncSnapshot(ctx context.Context, requesterID, gameID uuid.UUID, sincePly int32) (models.GameStateResponse, []models.GameMoveResponse, int32, error) {
	var (
		state       models.GameStateResponse
		moveUpdates []models.GameMoveResponse
		latestPly   int32
	)

	err := s.store.ExecTx(ctx, func(qtx *db.Queries) error {
		now := time.Now().UTC()
		game, moves, err := s.loadAndMaybeFinalizeGameTx(ctx, qtx, requesterID, gameID, now)
		if err != nil {
			return err
		}

		state, err = s.buildGameState(ctx, game, requesterID, moves, now)
		if err != nil {
			return err
		}

		latestPly = int32(len(moves))
		moveUpdates = make([]models.GameMoveResponse, 0, len(moves))
		for _, move := range moves {
			if move.Ply <= sincePly {
				continue
			}
			moveUpdates = append(moveUpdates, models.ToGameMoveResponse(move))
		}

		return nil
	})
	if err != nil {
		var apiErr *models.APIError
		if errors.As(err, &apiErr) {
			return models.GameStateResponse{}, nil, 0, apiErr
		}
		return models.GameStateResponse{}, nil, 0, models.NewAPIError(http.StatusInternalServerError, "game_state_failed", "failed to build game state")
	}

	return state, moveUpdates, latestPly, nil
}

func (s *GameService) settleTimedOutGamesForUser(ctx context.Context, requesterID uuid.UUID) error {
	return s.store.ExecTx(ctx, func(qtx *db.Queries) error {
		return s.settleTimedOutGamesForUserTx(ctx, qtx, requesterID)
	})
}

func (s *GameService) settleTimedOutGamesForUserTx(ctx context.Context, qtx *db.Queries, requesterID uuid.UUID) error {
	activeGames, err := qtx.ListActiveGamesForUser(ctx, db.ListActiveGamesForUserParams{
		WhiteUserID: requesterID,
		Limit:       200,
		Offset:      0,
	})
	if err != nil {
		return fmt.Errorf("list active games for timeout settle: %w", err)
	}

	now := time.Now().UTC()
	for _, activeGame := range activeGames {
		lockedGame, err := qtx.GetGameByIDForUpdate(ctx, activeGame.ID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				continue
			}
			return fmt.Errorf("lock game for timeout settle: %w", err)
		}

		moves, err := qtx.ListGameMoves(ctx, lockedGame.ID)
		if err != nil {
			return fmt.Errorf("list game moves for timeout settle: %w", err)
		}

		if _, err := s.maybeFinalizeTimeoutLockedGameTx(ctx, qtx, lockedGame, moves, now); err != nil {
			return err
		}
	}

	return nil
}

func (s *GameService) loadAndMaybeFinalizeGameTx(ctx context.Context, qtx *db.Queries, requesterID, gameID uuid.UUID, now time.Time) (db.Game, []db.GameMove, error) {
	game, err := qtx.GetGameByIDForUpdate(ctx, gameID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return db.Game{}, nil, models.NewAPIError(http.StatusNotFound, "game_not_found", "game not found")
		}
		return db.Game{}, nil, fmt.Errorf("get game for update: %w", err)
	}

	if err := ensureGameParticipant(game, requesterID); err != nil {
		return db.Game{}, nil, err
	}

	moves, err := qtx.ListGameMoves(ctx, gameID)
	if err != nil {
		return db.Game{}, nil, fmt.Errorf("list game moves: %w", err)
	}

	game, err = s.maybeFinalizeTimeoutLockedGameTx(ctx, qtx, game, moves, now)
	if err != nil {
		return db.Game{}, nil, err
	}

	return game, moves, nil
}

func (s *GameService) maybeFinalizeTimeoutLockedGameTx(ctx context.Context, qtx *db.Queries, game db.Game, moves []db.GameMove, now time.Time) (db.Game, error) {
	if !isActiveGameStatus(game.Status) {
		return game, nil
	}

	engineGame, err := s.validator.RebuildGame(game.InitialFen, moves)
	if err != nil {
		return db.Game{}, models.NewAPIError(http.StatusInternalServerError, "game_state_corrupt", "stored game state is invalid")
	}

	whiteTimeLeft, blackTimeLeft, timeoutBy := currentClockState(game, engineGame.Position().Turn(), now)
	if timeoutBy == "" {
		return game, nil
	}

	result, err := timeoutResult(timeoutBy)
	if err != nil {
		return db.Game{}, err
	}

	finishedGame, err := s.finishGameTx(
		ctx,
		qtx,
		game,
		result,
		engineGame.Position().String(),
		strings.TrimSpace(engineGame.String()),
		whiteTimeLeft,
		blackTimeLeft,
	)
	if err != nil {
		return db.Game{}, err
	}

	return finishedGame, nil
}

func (s *GameService) buildGameState(ctx context.Context, game db.Game, requesterID uuid.UUID, moves []db.GameMove, now time.Time) (models.GameStateResponse, error) {
	engineGame, err := s.validator.RebuildGame(game.InitialFen, moves)
	if err != nil {
		return models.GameStateResponse{}, models.NewAPIError(http.StatusInternalServerError, "game_state_corrupt", "stored game state is invalid")
	}

	turn := engineGame.Position().Turn()
	whiteTimeLeft, blackTimeLeft, timeoutBy := currentClockState(game, turn, now)

	responseGame := models.ToGameResponse(game)
	responseGame.WhiteTimeLeftMs = whiteTimeLeft
	responseGame.BlackTimeLeftMs = blackTimeLeft
	playerCache := make(map[uuid.UUID]*models.GamePlayerResponse, 2)
	s.enrichGamePlayers(ctx, &responseGame, playerCache)

	myColor := "black"
	if requesterID == game.WhiteUserID {
		myColor = "white"
	}

	isMyTurn := false
	if isActiveGameStatus(game.Status) && timeoutBy == "" {
		if turn == chess.White {
			isMyTurn = myColor == "white"
		} else {
			isMyTurn = myColor == "black"
		}
	}

	var lastMove *models.GameMoveResponse
	if len(moves) > 0 {
		lm := models.ToGameMoveResponse(moves[len(moves)-1])
		lastMove = &lm
	}

	return models.GameStateResponse{
		Game:            responseGame,
		MoveCount:       int32(len(moves)),
		LastMove:        lastMove,
		Turn:            colorName(turn),
		MyColor:         myColor,
		IsMyTurn:        isMyTurn,
		WhiteTimeLeftMs: whiteTimeLeft,
		BlackTimeLeftMs: blackTimeLeft,
		ServerNow:       now,
		TimeoutBy:       timeoutBy,
	}, nil
}

func (s *GameService) enrichGamePlayers(ctx context.Context, game *models.GameResponse, cache map[uuid.UUID]*models.GamePlayerResponse) {
	if game == nil {
		return
	}

	game.WhitePlayer = s.loadGamePlayerSnapshot(ctx, game.WhiteUserID, cache)
	game.BlackPlayer = s.loadGamePlayerSnapshot(ctx, game.BlackUserID, cache)
}

func (s *GameService) loadGamePlayerSnapshot(ctx context.Context, userID uuid.UUID, cache map[uuid.UUID]*models.GamePlayerResponse) *models.GamePlayerResponse {
	if snapshot, ok := cache[userID]; ok {
		return snapshot
	}

	queries := s.store.Queries()
	user, err := queries.GetUserByID(ctx, userID)
	if err != nil {
		cache[userID] = nil
		return nil
	}

	profile, err := queries.GetUserProfile(ctx, userID)
	if err != nil {
		cache[userID] = nil
		return nil
	}

	snapshot := &models.GamePlayerResponse{
		ID:          user.ID,
		Username:    user.Username,
		DisplayName: profile.DisplayName,
		AvatarURL:   profile.AvatarUrl,
	}

	if rating, err := queries.GetUserRating(ctx, userID); err == nil {
		snapshot.Rating = rating.Rating
	}

	cache[userID] = snapshot
	return snapshot
}

func currentClockState(game db.Game, turn chess.Color, now time.Time) (whiteTimeLeft int64, blackTimeLeft int64, timeoutBy string) {
	whiteTimeLeft = game.WhiteTimeLeftMs
	blackTimeLeft = game.BlackTimeLeftMs

	if !isActiveGameStatus(game.Status) {
		return whiteTimeLeft, blackTimeLeft, ""
	}

	turnStartedAt := util.TimeFromPG(game.TurnStartedAt)
	if turnStartedAt.IsZero() {
		turnStartedAt = util.TimeFromPG(game.StartedAt)
	}
	if turnStartedAt.IsZero() {
		turnStartedAt = now
	}

	elapsedMs := now.Sub(turnStartedAt).Milliseconds()
	if elapsedMs < 0 {
		elapsedMs = 0
	}

	if turn == chess.White {
		whiteTimeLeft -= elapsedMs
		if whiteTimeLeft <= 0 {
			whiteTimeLeft = 0
			timeoutBy = "white"
		}
	} else {
		blackTimeLeft -= elapsedMs
		if blackTimeLeft <= 0 {
			blackTimeLeft = 0
			timeoutBy = "black"
		}
	}

	if whiteTimeLeft < 0 {
		whiteTimeLeft = 0
	}
	if blackTimeLeft < 0 {
		blackTimeLeft = 0
	}

	return whiteTimeLeft, blackTimeLeft, timeoutBy
}

func ensureGameParticipant(game db.Game, requesterID uuid.UUID) error {
	if game.WhiteUserID != requesterID && game.BlackUserID != requesterID {
		return models.NewAPIError(http.StatusForbidden, "not_a_participant", "only participants can access this game")
	}
	return nil
}

func isActiveGameStatus(status string) bool {
	return status == "in_progress" || status == "pending"
}

func colorName(turn chess.Color) string {
	if turn == chess.Black {
		return "black"
	}
	return "white"
}

func timeoutResult(timeoutBy string) (string, error) {
	switch timeoutBy {
	case "white":
		return "black_win", nil
	case "black":
		return "white_win", nil
	default:
		return "", models.NewAPIError(http.StatusInternalServerError, "invalid_timeout", "invalid timeout side")
	}
}

func (s *GameService) finishGameTx(
	ctx context.Context,
	qtx *db.Queries,
	game db.Game,
	result,
	finalFEN,
	pgn string,
	whiteTimeLeft,
	blackTimeLeft int64,
) (db.Game, error) {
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
		ID:              game.ID,
		Result:          result,
		FinalFen:        finalFEN,
		Pgn:             pgn,
		WhiteEloAfter:   newWhite,
		BlackEloAfter:   newBlack,
		WhiteEloDelta:   deltaWhite,
		BlackEloDelta:   deltaBlack,
		WhiteTimeLeftMs: whiteTimeLeft,
		BlackTimeLeftMs: blackTimeLeft,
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
