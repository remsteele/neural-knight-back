package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/remington/neural-knight-back/internal/middleware"
	"github.com/remington/neural-knight-back/internal/models"
)

// JoinQueue godoc
// @Summary Join matchmaking queue
// @Description Join queue with rating preference and time control. Returns either queued status or an immediate match.
// @Tags queue
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param payload body models.JoinQueueRequest true "Queue join payload"
// @Success 200 {object} models.SuccessResponse
// @Failure 400 {object} models.ErrorResponse
// @Failure 409 {object} models.ErrorResponse
// @Router /api/v1/queue/join [post]
func (h *Handler) JoinQueue(c *gin.Context) {
	userID := middleware.MustUserID(c)

	var req models.JoinQueueRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, models.NewAPIError(http.StatusBadRequest, "invalid_payload", err.Error()))
		return
	}

	response, err := h.services.Queue.JoinQueue(c.Request.Context(), userID, req)
	if err != nil {
		respondError(c, err)
		return
	}

	respondData(c, http.StatusOK, response)
}

// QueueStatus godoc
// @Summary Queue status
// @Description Get whether the authenticated user is in queue and current queue options
// @Tags queue
// @Produce json
// @Security BearerAuth
// @Success 200 {object} models.SuccessResponse
// @Failure 401 {object} models.ErrorResponse
// @Router /api/v1/queue/status [get]
func (h *Handler) QueueStatus(c *gin.Context) {
	userID := middleware.MustUserID(c)

	status, err := h.services.Queue.GetQueueStatus(c.Request.Context(), userID)
	if err != nil {
		respondError(c, err)
		return
	}

	respondData(c, http.StatusOK, status)
}

// LeaveQueue godoc
// @Summary Leave matchmaking queue
// @Description Remove current user from matchmaking queue
// @Tags queue
// @Produce json
// @Security BearerAuth
// @Success 200 {object} models.SuccessResponse
// @Failure 401 {object} models.ErrorResponse
// @Router /api/v1/queue/leave [post]
func (h *Handler) LeaveQueue(c *gin.Context) {
	userID := middleware.MustUserID(c)

	if err := h.services.Queue.LeaveQueue(c.Request.Context(), userID); err != nil {
		respondError(c, err)
		return
	}

	respondData(c, http.StatusOK, gin.H{"message": "left queue"})
}
