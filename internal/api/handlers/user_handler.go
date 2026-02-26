package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/remington/neural-knight-back/internal/middleware"
	"github.com/remington/neural-knight-back/internal/models"
	"github.com/remington/neural-knight-back/internal/util"
)

// GetUser godoc
// @Summary Get user by ID
// @Description Get public account details and rating
// @Tags users
// @Produce json
// @Security BearerAuth
// @Param id path string true "User ID"
// @Success 200 {object} models.SuccessResponse
// @Failure 404 {object} models.ErrorResponse
// @Router /api/v1/users/{id} [get]
func (h *Handler) GetUser(c *gin.Context) {
	userID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		respondError(c, models.NewAPIError(http.StatusBadRequest, "invalid_user_id", "invalid user id"))
		return
	}

	user, err := h.services.User.GetByID(c.Request.Context(), userID)
	if err != nil {
		respondError(c, err)
		return
	}

	respondData(c, http.StatusOK, user)
}

// UpdateMyProfile godoc
// @Summary Update my profile
// @Description Update display name, bio, country, avatar URL
// @Tags users
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param payload body models.UpdateMyProfileRequest true "Profile update payload"
// @Success 200 {object} models.SuccessResponse
// @Failure 400 {object} models.ErrorResponse
// @Router /api/v1/users/me/profile [patch]
func (h *Handler) UpdateMyProfile(c *gin.Context) {
	userID := middleware.MustUserID(c)

	var req models.UpdateMyProfileRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, models.NewAPIError(http.StatusBadRequest, "invalid_payload", err.Error()))
		return
	}

	updatedUser, err := h.services.User.UpdateProfile(c.Request.Context(), userID, req)
	if err != nil {
		respondError(c, err)
		return
	}

	respondData(c, http.StatusOK, updatedUser)
}

// Leaderboard godoc
// @Summary Leaderboard
// @Description Get users sorted by rating descending
// @Tags users
// @Produce json
// @Security BearerAuth
// @Param limit query int false "Page size" default(20)
// @Param offset query int false "Page offset" default(0)
// @Success 200 {object} models.SuccessResponse
// @Failure 400 {object} models.ErrorResponse
// @Router /api/v1/users/leaderboard [get]
func (h *Handler) Leaderboard(c *gin.Context) {
	p, err := util.ParsePagination(c.Query("limit"), c.Query("offset"), 20, 100)
	if err != nil {
		respondError(c, models.NewAPIError(http.StatusBadRequest, "invalid_pagination", err.Error()))
		return
	}

	entries, err := h.services.User.Leaderboard(c.Request.Context(), p.Limit, p.Offset)
	if err != nil {
		respondError(c, err)
		return
	}

	respondData(c, http.StatusOK, gin.H{
		"items":  entries,
		"limit":  p.Limit,
		"offset": p.Offset,
	})
}
