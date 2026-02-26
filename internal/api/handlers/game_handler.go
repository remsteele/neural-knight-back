package handlers

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/remington/neural-knight-back/internal/middleware"
	"github.com/remington/neural-knight-back/internal/models"
	"github.com/remington/neural-knight-back/internal/util"
)

// CreateGame godoc
// @Summary Create game
// @Description Start a new game against another player
// @Tags games
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param payload body models.CreateGameRequest true "Create game payload"
// @Success 201 {object} models.SuccessResponse
// @Failure 400 {object} models.ErrorResponse
// @Failure 404 {object} models.ErrorResponse
// @Router /api/v1/games [post]
func (h *Handler) CreateGame(c *gin.Context) {
	userID := middleware.MustUserID(c)

	var req models.CreateGameRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, models.NewAPIError(http.StatusBadRequest, "invalid_payload", err.Error()))
		return
	}

	game, err := h.services.Game.CreateGame(c.Request.Context(), userID, req)
	if err != nil {
		respondError(c, err)
		return
	}

	respondData(c, http.StatusCreated, game)
}

// GetGame godoc
// @Summary Get game details
// @Description Get a game by ID if requester is one of the players
// @Tags games
// @Produce json
// @Security BearerAuth
// @Param id path string true "Game ID"
// @Success 200 {object} models.SuccessResponse
// @Failure 403 {object} models.ErrorResponse
// @Failure 404 {object} models.ErrorResponse
// @Router /api/v1/games/{id} [get]
func (h *Handler) GetGame(c *gin.Context) {
	userID := middleware.MustUserID(c)
	gameID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		respondError(c, models.NewAPIError(http.StatusBadRequest, "invalid_game_id", "invalid game id"))
		return
	}

	game, err := h.services.Game.GetGame(c.Request.Context(), userID, gameID)
	if err != nil {
		respondError(c, err)
		return
	}

	respondData(c, http.StatusOK, game)
}

// GetGameState godoc
// @Summary Get live game state
// @Description Get live board metadata and server-calculated remaining clock for each side
// @Tags games
// @Produce json
// @Security BearerAuth
// @Param id path string true "Game ID"
// @Success 200 {object} models.GameStateSuccessResponse
// @Failure 403 {object} models.ErrorResponse
// @Failure 404 {object} models.ErrorResponse
// @Router /api/v1/games/{id}/state [get]
func (h *Handler) GetGameState(c *gin.Context) {
	userID := middleware.MustUserID(c)
	gameID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		respondError(c, models.NewAPIError(http.StatusBadRequest, "invalid_game_id", "invalid game id"))
		return
	}

	state, err := h.services.Game.GetGameState(c.Request.Context(), userID, gameID)
	if err != nil {
		respondError(c, err)
		return
	}

	respondData(c, http.StatusOK, state)
}

// SyncGame godoc
// @Summary Sync game updates
// @Description Long-poll endpoint for incremental moves and live state updates
// @Tags games
// @Produce json
// @Security BearerAuth
// @Param id path string true "Game ID"
// @Param since_ply query int false "Return moves with ply greater than this value" default(0)
// @Param wait_ms query int false "Long-poll wait time in milliseconds (0-15000)" default(0)
// @Success 200 {object} models.GameSyncSuccessResponse
// @Failure 400 {object} models.ErrorResponse
// @Failure 403 {object} models.ErrorResponse
// @Failure 404 {object} models.ErrorResponse
// @Router /api/v1/games/{id}/sync [get]
func (h *Handler) SyncGame(c *gin.Context) {
	userID := middleware.MustUserID(c)
	gameID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		respondError(c, models.NewAPIError(http.StatusBadRequest, "invalid_game_id", "invalid game id"))
		return
	}

	sincePly := int32(0)
	if rawSince := strings.TrimSpace(c.Query("since_ply")); rawSince != "" {
		parsed, err := strconv.Atoi(rawSince)
		if err != nil {
			respondError(c, models.NewAPIError(http.StatusBadRequest, "invalid_since_ply", "since_ply must be an integer"))
			return
		}
		sincePly = int32(parsed)
	}

	waitMs := 0
	if rawWait := strings.TrimSpace(c.Query("wait_ms")); rawWait != "" {
		parsed, err := strconv.Atoi(rawWait)
		if err != nil {
			respondError(c, models.NewAPIError(http.StatusBadRequest, "invalid_wait_ms", "wait_ms must be an integer"))
			return
		}
		waitMs = parsed
	}

	response, err := h.services.Game.SyncGame(c.Request.Context(), userID, gameID, sincePly, waitMs)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return
		}
		respondError(c, err)
		return
	}

	respondData(c, http.StatusOK, response)
}

// ListGames godoc
// @Summary List my games
// @Description List games for authenticated user; optional filters by status and result
// @Tags games
// @Produce json
// @Security BearerAuth
// @Param status query string false "Filter by status: active|finished|aborted"
// @Param result query string false "Filter by result: white_win|black_win|draw"
// @Param limit query int false "Page size" default(20)
// @Param offset query int false "Page offset" default(0)
// @Success 200 {object} models.SuccessResponse
// @Failure 400 {object} models.ErrorResponse
// @Router /api/v1/games [get]
func (h *Handler) ListGames(c *gin.Context) {
	userID := middleware.MustUserID(c)

	p, err := util.ParsePagination(c.Query("limit"), c.Query("offset"), 20, 100)
	if err != nil {
		respondError(c, models.NewAPIError(http.StatusBadRequest, "invalid_pagination", err.Error()))
		return
	}

	status := strings.TrimSpace(c.Query("status"))
	result := strings.TrimSpace(c.Query("result"))

	games, err := h.services.Game.ListGames(c.Request.Context(), userID, p.Limit, p.Offset, status, result)
	if err != nil {
		respondError(c, err)
		return
	}

	respondData(c, http.StatusOK, gin.H{
		"items":  games,
		"limit":  p.Limit,
		"offset": p.Offset,
		"count":  len(games),
	})
}

// ListMoves godoc
// @Summary List game moves
// @Description List validated game moves in chronological order
// @Tags games
// @Produce json
// @Security BearerAuth
// @Param id path string true "Game ID"
// @Success 200 {object} models.SuccessResponse
// @Failure 403 {object} models.ErrorResponse
// @Failure 404 {object} models.ErrorResponse
// @Router /api/v1/games/{id}/moves [get]
func (h *Handler) ListMoves(c *gin.Context) {
	userID := middleware.MustUserID(c)
	gameID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		respondError(c, models.NewAPIError(http.StatusBadRequest, "invalid_game_id", "invalid game id"))
		return
	}

	moves, err := h.services.Game.ListMoves(c.Request.Context(), userID, gameID)
	if err != nil {
		respondError(c, err)
		return
	}

	respondData(c, http.StatusOK, gin.H{
		"items": moves,
		"count": len(moves),
	})
}

// MakeMove godoc
// @Summary Make a move
// @Description Submit a move in UCI or SAN format; server validates legality, enforces turn clocks, and updates canonical PGN/FEN
// @Tags games
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path string true "Game ID"
// @Param payload body models.MakeMoveRequest true "Move payload"
// @Success 200 {object} models.SuccessResponse
// @Failure 400 {object} models.ErrorResponse
// @Failure 403 {object} models.ErrorResponse
// @Failure 409 {object} models.ErrorResponse
// @Router /api/v1/games/{id}/moves [post]
func (h *Handler) MakeMove(c *gin.Context) {
	userID := middleware.MustUserID(c)
	gameID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		respondError(c, models.NewAPIError(http.StatusBadRequest, "invalid_game_id", "invalid game id"))
		return
	}

	var req models.MakeMoveRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, models.NewAPIError(http.StatusBadRequest, "invalid_payload", err.Error()))
		return
	}

	response, err := h.services.Game.MakeMove(c.Request.Context(), userID, gameID, req.Move)
	if err != nil {
		respondError(c, err)
		return
	}

	respondData(c, http.StatusOK, response)
}

// FinishGame godoc
// @Summary Finish game
// @Description Mark game as finished using validated game state and update Elo for rated games only
// @Tags games
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path string true "Game ID"
// @Param payload body models.FinishGameRequest true "Finish game payload"
// @Success 200 {object} models.SuccessResponse
// @Failure 400 {object} models.ErrorResponse
// @Failure 403 {object} models.ErrorResponse
// @Failure 409 {object} models.ErrorResponse
// @Router /api/v1/games/{id}/finish [post]
func (h *Handler) FinishGame(c *gin.Context) {
	userID := middleware.MustUserID(c)
	gameID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		respondError(c, models.NewAPIError(http.StatusBadRequest, "invalid_game_id", "invalid game id"))
		return
	}

	var req models.FinishGameRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, models.NewAPIError(http.StatusBadRequest, "invalid_payload", err.Error()))
		return
	}

	game, err := h.services.Game.FinishGame(c.Request.Context(), userID, gameID, req)
	if err != nil {
		respondError(c, err)
		return
	}

	respondData(c, http.StatusOK, game)
}

// ResignGame godoc
// @Summary Resign game
// @Description Resign the active game and award the win to the opponent
// @Tags games
// @Produce json
// @Security BearerAuth
// @Param id path string true "Game ID"
// @Success 200 {object} models.SuccessResponse
// @Failure 403 {object} models.ErrorResponse
// @Failure 409 {object} models.ErrorResponse
// @Router /api/v1/games/{id}/resign [post]
func (h *Handler) ResignGame(c *gin.Context) {
	userID := middleware.MustUserID(c)
	gameID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		respondError(c, models.NewAPIError(http.StatusBadRequest, "invalid_game_id", "invalid game id"))
		return
	}

	game, err := h.services.Game.ResignGame(c.Request.Context(), userID, gameID)
	if err != nil {
		respondError(c, err)
		return
	}

	respondData(c, http.StatusOK, game)
}

// AbortGame godoc
// @Summary Abort game
// @Description Abort a game that has not finished
// @Tags games
// @Produce json
// @Security BearerAuth
// @Param id path string true "Game ID"
// @Success 200 {object} models.SuccessResponse
// @Failure 403 {object} models.ErrorResponse
// @Failure 409 {object} models.ErrorResponse
// @Router /api/v1/games/{id}/abort [post]
func (h *Handler) AbortGame(c *gin.Context) {
	userID := middleware.MustUserID(c)
	gameID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		respondError(c, models.NewAPIError(http.StatusBadRequest, "invalid_game_id", "invalid game id"))
		return
	}

	game, err := h.services.Game.AbortGame(c.Request.Context(), userID, gameID)
	if err != nil {
		respondError(c, err)
		return
	}

	respondData(c, http.StatusOK, game)
}
