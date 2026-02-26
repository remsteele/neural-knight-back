package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/remington/neural-knight-back/internal/middleware"
	"github.com/remington/neural-knight-back/internal/models"
)

// Register godoc
// @Summary Register user
// @Description Create a new user account with profile and initial rating
// @Tags auth
// @Accept json
// @Produce json
// @Param payload body models.RegisterRequest true "Register payload"
// @Success 201 {object} models.SuccessResponse
// @Failure 400 {object} models.ErrorResponse
// @Failure 409 {object} models.ErrorResponse
// @Router /api/v1/auth/register [post]
func (h *Handler) Register(c *gin.Context) {
	var req models.RegisterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, models.NewAPIError(http.StatusBadRequest, "invalid_payload", err.Error()))
		return
	}

	response, err := h.services.Auth.Register(c.Request.Context(), req)
	if err != nil {
		respondError(c, err)
		return
	}

	respondData(c, http.StatusCreated, response)
}

// Login godoc
// @Summary Login
// @Description Login with username/email and password
// @Tags auth
// @Accept json
// @Produce json
// @Param payload body models.LoginRequest true "Login payload"
// @Success 200 {object} models.SuccessResponse
// @Failure 400 {object} models.ErrorResponse
// @Failure 401 {object} models.ErrorResponse
// @Router /api/v1/auth/login [post]
func (h *Handler) Login(c *gin.Context) {
	var req models.LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, models.NewAPIError(http.StatusBadRequest, "invalid_payload", err.Error()))
		return
	}

	response, err := h.services.Auth.Login(c.Request.Context(), req)
	if err != nil {
		respondError(c, err)
		return
	}

	respondData(c, http.StatusOK, response)
}

// Refresh godoc
// @Summary Refresh tokens
// @Description Rotate refresh token and issue a new token pair
// @Tags auth
// @Accept json
// @Produce json
// @Param payload body models.RefreshTokenRequest true "Refresh payload"
// @Success 200 {object} models.SuccessResponse
// @Failure 400 {object} models.ErrorResponse
// @Failure 401 {object} models.ErrorResponse
// @Router /api/v1/auth/refresh [post]
func (h *Handler) Refresh(c *gin.Context) {
	var req models.RefreshTokenRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, models.NewAPIError(http.StatusBadRequest, "invalid_payload", err.Error()))
		return
	}

	response, err := h.services.Auth.Refresh(c.Request.Context(), req.RefreshToken)
	if err != nil {
		respondError(c, err)
		return
	}

	respondData(c, http.StatusOK, response)
}

// Logout godoc
// @Summary Logout current session
// @Description Revoke current refresh token session
// @Tags auth
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param payload body models.LogoutRequest true "Logout payload"
// @Success 200 {object} models.SuccessResponse
// @Failure 400 {object} models.ErrorResponse
// @Failure 401 {object} models.ErrorResponse
// @Router /api/v1/auth/logout [post]
func (h *Handler) Logout(c *gin.Context) {
	var req models.LogoutRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, models.NewAPIError(http.StatusBadRequest, "invalid_payload", err.Error()))
		return
	}

	if err := h.services.Auth.Logout(c.Request.Context(), req.RefreshToken); err != nil {
		respondError(c, err)
		return
	}

	respondData(c, http.StatusOK, gin.H{"message": "logged out"})
}

// LogoutAll godoc
// @Summary Logout all sessions
// @Description Revoke all refresh tokens for current user
// @Tags auth
// @Produce json
// @Security BearerAuth
// @Success 200 {object} models.SuccessResponse
// @Failure 401 {object} models.ErrorResponse
// @Router /api/v1/auth/logout-all [post]
func (h *Handler) LogoutAll(c *gin.Context) {
	userID := middleware.MustUserID(c)
	if err := h.services.Auth.LogoutAll(c.Request.Context(), userID); err != nil {
		respondError(c, err)
		return
	}

	respondData(c, http.StatusOK, gin.H{"message": "all sessions revoked"})
}

// Me godoc
// @Summary Get my account
// @Description Get current authenticated user profile/rating/account
// @Tags auth
// @Produce json
// @Security BearerAuth
// @Success 200 {object} models.SuccessResponse
// @Failure 401 {object} models.ErrorResponse
// @Router /api/v1/auth/me [get]
func (h *Handler) Me(c *gin.Context) {
	userID := middleware.MustUserID(c)
	user, err := h.services.Auth.Me(c.Request.Context(), userID)
	if err != nil {
		respondError(c, err)
		return
	}

	respondData(c, http.StatusOK, user)
}
