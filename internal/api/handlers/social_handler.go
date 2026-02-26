package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/remington/neural-knight-back/internal/middleware"
	"github.com/remington/neural-knight-back/internal/models"
	"github.com/remington/neural-knight-back/internal/util"
)

func (h *Handler) FriendsOverview(c *gin.Context) {
	userID := middleware.MustUserID(c)

	p, err := util.ParsePagination(c.Query("limit"), c.Query("offset"), 20, 100)
	if err != nil {
		respondError(c, models.NewAPIError(http.StatusBadRequest, "invalid_pagination", err.Error()))
		return
	}

	response, err := h.services.Social.Overview(c.Request.Context(), userID, p.Limit, p.Offset)
	if err != nil {
		respondError(c, err)
		return
	}

	respondData(c, http.StatusOK, response)
}

func (h *Handler) ListFriends(c *gin.Context) {
	userID := middleware.MustUserID(c)

	friends, err := h.services.Social.ListFriends(c.Request.Context(), userID)
	if err != nil {
		respondError(c, err)
		return
	}

	respondData(c, http.StatusOK, gin.H{
		"items": friends,
		"count": len(friends),
	})
}

func (h *Handler) ListFriendRequests(c *gin.Context) {
	userID := middleware.MustUserID(c)

	p, err := util.ParsePagination(c.Query("limit"), c.Query("offset"), 20, 100)
	if err != nil {
		respondError(c, models.NewAPIError(http.StatusBadRequest, "invalid_pagination", err.Error()))
		return
	}

	response, err := h.services.Social.ListFriendRequests(c.Request.Context(), userID, p.Limit, p.Offset)
	if err != nil {
		respondError(c, err)
		return
	}

	respondData(c, http.StatusOK, response)
}

func (h *Handler) SendFriendRequest(c *gin.Context) {
	userID := middleware.MustUserID(c)

	var req models.SendFriendRequestRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, models.NewAPIError(http.StatusBadRequest, "invalid_payload", err.Error()))
		return
	}

	response, err := h.services.Social.SendFriendRequest(c.Request.Context(), userID, req)
	if err != nil {
		respondError(c, err)
		return
	}

	respondData(c, http.StatusCreated, response)
}

func (h *Handler) AcceptFriendRequest(c *gin.Context) {
	userID := middleware.MustUserID(c)
	requestID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		respondError(c, models.NewAPIError(http.StatusBadRequest, "invalid_request_id", "invalid request id"))
		return
	}

	response, err := h.services.Social.RespondFriendRequest(c.Request.Context(), userID, requestID, true)
	if err != nil {
		respondError(c, err)
		return
	}

	respondData(c, http.StatusOK, response)
}

func (h *Handler) DeclineFriendRequest(c *gin.Context) {
	userID := middleware.MustUserID(c)
	requestID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		respondError(c, models.NewAPIError(http.StatusBadRequest, "invalid_request_id", "invalid request id"))
		return
	}

	response, err := h.services.Social.RespondFriendRequest(c.Request.Context(), userID, requestID, false)
	if err != nil {
		respondError(c, err)
		return
	}

	respondData(c, http.StatusOK, response)
}

func (h *Handler) RemoveFriend(c *gin.Context) {
	userID := middleware.MustUserID(c)
	friendUserID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		respondError(c, models.NewAPIError(http.StatusBadRequest, "invalid_friend_id", "invalid friend id"))
		return
	}

	if err := h.services.Social.RemoveFriend(c.Request.Context(), userID, friendUserID); err != nil {
		respondError(c, err)
		return
	}

	respondData(c, http.StatusOK, gin.H{"message": "friend removed"})
}

func (h *Handler) ListChallenges(c *gin.Context) {
	userID := middleware.MustUserID(c)

	p, err := util.ParsePagination(c.Query("limit"), c.Query("offset"), 20, 100)
	if err != nil {
		respondError(c, models.NewAPIError(http.StatusBadRequest, "invalid_pagination", err.Error()))
		return
	}

	response, err := h.services.Social.ListChallenges(c.Request.Context(), userID, p.Limit, p.Offset)
	if err != nil {
		respondError(c, err)
		return
	}

	respondData(c, http.StatusOK, response)
}

func (h *Handler) CreateChallenge(c *gin.Context) {
	userID := middleware.MustUserID(c)

	var req models.CreateChallengeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, models.NewAPIError(http.StatusBadRequest, "invalid_payload", err.Error()))
		return
	}

	response, err := h.services.Social.CreateChallenge(c.Request.Context(), userID, req)
	if err != nil {
		respondError(c, err)
		return
	}

	respondData(c, http.StatusCreated, response)
}

func (h *Handler) AcceptChallenge(c *gin.Context) {
	userID := middleware.MustUserID(c)
	challengeID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		respondError(c, models.NewAPIError(http.StatusBadRequest, "invalid_challenge_id", "invalid challenge id"))
		return
	}

	response, err := h.services.Social.AcceptChallenge(c.Request.Context(), userID, challengeID)
	if err != nil {
		respondError(c, err)
		return
	}

	respondData(c, http.StatusOK, response)
}

func (h *Handler) DeclineChallenge(c *gin.Context) {
	userID := middleware.MustUserID(c)
	challengeID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		respondError(c, models.NewAPIError(http.StatusBadRequest, "invalid_challenge_id", "invalid challenge id"))
		return
	}

	response, err := h.services.Social.DeclineChallenge(c.Request.Context(), userID, challengeID)
	if err != nil {
		respondError(c, err)
		return
	}

	respondData(c, http.StatusOK, response)
}

func (h *Handler) CancelChallenge(c *gin.Context) {
	userID := middleware.MustUserID(c)
	challengeID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		respondError(c, models.NewAPIError(http.StatusBadRequest, "invalid_challenge_id", "invalid challenge id"))
		return
	}

	response, err := h.services.Social.CancelChallenge(c.Request.Context(), userID, challengeID)
	if err != nil {
		respondError(c, err)
		return
	}

	respondData(c, http.StatusOK, response)
}

func (h *Handler) RequestRematch(c *gin.Context) {
	userID := middleware.MustUserID(c)
	gameID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		respondError(c, models.NewAPIError(http.StatusBadRequest, "invalid_game_id", "invalid game id"))
		return
	}

	var req models.CreateRematchRequest
	if c.Request.ContentLength > 0 {
		if err := c.ShouldBindJSON(&req); err != nil {
			respondError(c, models.NewAPIError(http.StatusBadRequest, "invalid_payload", err.Error()))
			return
		}
	}

	response, err := h.services.Social.CreateRematchChallenge(c.Request.Context(), userID, gameID, req)
	if err != nil {
		respondError(c, err)
		return
	}

	respondData(c, http.StatusCreated, response)
}

func (h *Handler) ListNotifications(c *gin.Context) {
	userID := middleware.MustUserID(c)

	p, err := util.ParsePagination(c.Query("limit"), c.Query("offset"), 25, 200)
	if err != nil {
		respondError(c, models.NewAPIError(http.StatusBadRequest, "invalid_pagination", err.Error()))
		return
	}

	response, err := h.services.Social.ListNotifications(c.Request.Context(), userID, p.Limit, p.Offset)
	if err != nil {
		respondError(c, err)
		return
	}

	respondData(c, http.StatusOK, response)
}

func (h *Handler) MarkNotificationRead(c *gin.Context) {
	userID := middleware.MustUserID(c)
	notificationID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		respondError(c, models.NewAPIError(http.StatusBadRequest, "invalid_notification_id", "invalid notification id"))
		return
	}

	response, err := h.services.Social.MarkNotificationRead(c.Request.Context(), userID, notificationID)
	if err != nil {
		respondError(c, err)
		return
	}

	respondData(c, http.StatusOK, response)
}

func (h *Handler) MarkAllNotificationsRead(c *gin.Context) {
	userID := middleware.MustUserID(c)

	if err := h.services.Social.MarkAllNotificationsRead(c.Request.Context(), userID); err != nil {
		respondError(c, err)
		return
	}

	respondData(c, http.StatusOK, gin.H{"message": "all notifications marked as read"})
}
