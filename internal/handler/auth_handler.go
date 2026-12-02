package handler

import (
	"github.com/gin-gonic/gin"

	"mbahris-api/internal/dto"
	"mbahris-api/internal/middleware"
	"mbahris-api/internal/service"
	"mbahris-api/internal/utils"
)

// AuthHandler menangani endpoint autentikasi.
type AuthHandler struct {
	auth service.AuthService
}

// NewAuthHandler membuat AuthHandler.
func NewAuthHandler(auth service.AuthService) *AuthHandler {
	return &AuthHandler{auth: auth}
}

// Login menangani POST /api/v1/auth/login.
func (h *AuthHandler) Login(c *gin.Context) {
	var req dto.LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.ValidationError(c, utils.MessageValidationFailed, bindErrorMap(err))
		return
	}
	if errs := utils.Validate(req); errs != nil {
		utils.ValidationError(c, utils.MessageValidationFailed, errs)
		return
	}

	res, err := h.auth.Login(c.Request.Context(), req)
	if err != nil {
		respondError(c, err)
		return
	}

	utils.OK(c, "Login berhasil.", res)
}

// Refresh menangani POST /api/v1/auth/refresh.
func (h *AuthHandler) Refresh(c *gin.Context) {
	var req dto.RefreshRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.ValidationError(c, utils.MessageValidationFailed, bindErrorMap(err))
		return
	}
	if errs := utils.Validate(req); errs != nil {
		utils.ValidationError(c, utils.MessageValidationFailed, errs)
		return
	}

	res, err := h.auth.Refresh(c.Request.Context(), req.RefreshToken)
	if err != nil {
		respondError(c, err)
		return
	}

	utils.OK(c, "Token berhasil diperbarui.", res)
}

// Me menangani GET /api/v1/auth/me (butuh Bearer token).
func (h *AuthHandler) Me(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		utils.Unauthorized(c, utils.MessageUnauthenticated, utils.CodeUnauthenticated)
		return
	}

	res, err := h.auth.Me(c.Request.Context(), userID)
	if err != nil {
		respondError(c, err)
		return
	}

	utils.OK(c, utils.MessageOK, gin.H{"user": res})
}

// Logout menangani POST /api/v1/auth/logout (butuh Bearer token).
func (h *AuthHandler) Logout(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		utils.Unauthorized(c, utils.MessageUnauthenticated, utils.CodeUnauthenticated)
		return
	}

	// Body bersifat opsional (berisi refresh_token untuk dicabut).
	var req dto.LogoutRequest
	if c.Request.Body != nil && c.Request.ContentLength != 0 {
		if err := c.ShouldBindJSON(&req); err != nil {
			utils.ValidationError(c, utils.MessageValidationFailed, bindErrorMap(err))
			return
		}
	}

	if err := h.auth.Logout(c.Request.Context(), userID, req.RefreshToken); err != nil {
		respondError(c, err)
		return
	}

	utils.OK(c, "Logout berhasil.", nil)
}

// ChangePassword menangani PUT /api/v1/auth/password (butuh Bearer token).
func (h *AuthHandler) ChangePassword(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		utils.Unauthorized(c, utils.MessageUnauthenticated, utils.CodeUnauthenticated)
		return
	}

	var req dto.ChangePasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.ValidationError(c, utils.MessageValidationFailed, bindErrorMap(err))
		return
	}
	if errs := utils.Validate(req); errs != nil {
		utils.ValidationError(c, utils.MessageValidationFailed, errs)
		return
	}

	if err := h.auth.ChangePassword(c.Request.Context(), userID, req); err != nil {
		respondError(c, err)
		return
	}

	utils.OK(c, "Password berhasil diperbarui.", nil)
}

// ForgotPassword menangani POST /api/v1/auth/forgot-password (publik).
func (h *AuthHandler) ForgotPassword(c *gin.Context) {
	var req dto.ForgotPasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.ValidationError(c, utils.MessageValidationFailed, bindErrorMap(err))
		return
	}
	if errs := utils.Validate(req); errs != nil {
		utils.ValidationError(c, utils.MessageValidationFailed, errs)
		return
	}

	if err := h.auth.ForgotPassword(c.Request.Context(), req); err != nil {
		respondError(c, err)
		return
	}

	utils.OK(c, "Tautan reset password telah dikirim ke email Anda.", nil)
}

// ResetPassword menangani POST /api/v1/auth/reset-password (publik).
func (h *AuthHandler) ResetPassword(c *gin.Context) {
	var req dto.ResetPasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.ValidationError(c, utils.MessageValidationFailed, bindErrorMap(err))
		return
	}
	if errs := utils.Validate(req); errs != nil {
		utils.ValidationError(c, utils.MessageValidationFailed, errs)
		return
	}

	if err := h.auth.ResetPassword(c.Request.Context(), req); err != nil {
		respondError(c, err)
		return
	}

	utils.OK(c, "Password Anda berhasil direset.", nil)
}
