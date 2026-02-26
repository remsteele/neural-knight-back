package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/remington/neural-knight-back/internal/middleware"
	"github.com/remington/neural-knight-back/internal/models"
	"github.com/remington/neural-knight-back/internal/util"
)

// ListChatMessages godoc
// @Summary List game chat messages
// @Description List chat messages for a game (participants only)
// @Tags chat
// @Produce json
// @Security BearerAuth
// @Param id path string true "Game ID"
// @Param limit query int false "Page size" default(50)
// @Param offset query int false "Page offset" default(0)
// @Success 200 {object} models.SuccessResponse
// @Failure 403 {object} models.ErrorResponse
// @Router /api/v1/games/{id}/chat [get]
func (h *Handler) ListChatMessages(c *gin.Context) {
	userID := middleware.MustUserID(c)
	gameID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		respondError(c, models.NewAPIError(http.StatusBadRequest, "invalid_game_id", "invalid game id"))
		return
	}

	p, err := util.ParsePagination(c.Query("limit"), c.Query("offset"), 50, 200)
	if err != nil {
		respondError(c, models.NewAPIError(http.StatusBadRequest, "invalid_pagination", err.Error()))
		return
	}

	messages, err := h.services.Chat.ListMessages(c.Request.Context(), userID, gameID, p.Limit, p.Offset)
	if err != nil {
		respondError(c, err)
		return
	}

	respondData(c, http.StatusOK, gin.H{
		"items":  messages,
		"limit":  p.Limit,
		"offset": p.Offset,
		"count":  len(messages),
	})
}

// PostChatMessage godoc
// @Summary Send game chat message
// @Description Post a chat message to a game (participants only)
// @Tags chat
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path string true "Game ID"
// @Param payload body models.PostChatMessageRequest true "Chat message payload"
// @Success 201 {object} models.SuccessResponse
// @Failure 400 {object} models.ErrorResponse
// @Failure 403 {object} models.ErrorResponse
// @Router /api/v1/games/{id}/chat [post]
func (h *Handler) PostChatMessage(c *gin.Context) {
	userID := middleware.MustUserID(c)
	gameID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		respondError(c, models.NewAPIError(http.StatusBadRequest, "invalid_game_id", "invalid game id"))
		return
	}

	var req models.PostChatMessageRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, models.NewAPIError(http.StatusBadRequest, "invalid_payload", err.Error()))
		return
	}

	message, err := h.services.Chat.PostMessage(c.Request.Context(), userID, gameID, req.Message)
	if err != nil {
		respondError(c, err)
		return
	}

	respondData(c, http.StatusCreated, message)
}
