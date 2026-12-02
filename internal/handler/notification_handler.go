package handler

import (
	"github.com/gin-gonic/gin"

	"mbahris-api/internal/dto"
	"mbahris-api/internal/service/notification"
	"mbahris-api/internal/utils"
)

// NotificationHandler menangani endpoint fitur notifikasi (API_BLUEPRINT_GO.md §6.7):
// penerima webhook dari Laravel + endpoint in-app untuk aplikasi Android.
type NotificationHandler struct {
	notifications notification.NotificationService
}

// NewNotificationHandler membuat NotificationHandler.
func NewNotificationHandler(notifications notification.NotificationService) *NotificationHandler {
	return &NotificationHandler{notifications: notifications}
}

// Receive menangani `POST /api/v1/internal/notifications` (webhook dari Laravel).
// Bersifat idempotent via `event_id`/header `Idempotency-Key`.
func (h *NotificationHandler) Receive(c *gin.Context) {
	var req dto.WebhookNotificationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.ValidationError(c, utils.MessageValidationFailed, bindErrorMap(err))
		return
	}
	if errs := utils.Validate(req); errs != nil {
		utils.ValidationError(c, utils.MessageValidationFailed, errs)
		return
	}

	response, duplicate, err := h.notifications.Receive(c.Request.Context(), req, c.GetHeader("Idempotency-Key"))
	if err != nil {
		respondError(c, err)
		return
	}

	message := "Notifikasi diterima dan diteruskan."
	if duplicate {
		message = "Notifikasi sudah pernah diterima (idempotent)."
	}
	utils.OK(c, message, response)
}

// List menangani `GET /api/v1/notifications`.
func (h *NotificationHandler) List(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}

	var query dto.NotificationListQuery
	if err := c.ShouldBindQuery(&query); err != nil {
		utils.ValidationError(c, utils.MessageValidationFailed, bindErrorMap(err))
		return
	}

	items, total, err := h.notifications.List(c.Request.Context(), userID, query)
	if err != nil {
		respondError(c, err)
		return
	}

	utils.OKList(c, utils.MessageOK, items, utils.NewMeta(query.Page, query.PerPage, total))
}

// UnreadCount menangani `GET /api/v1/notifications/unread-count`.
func (h *NotificationHandler) UnreadCount(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}

	count, err := h.notifications.UnreadCount(c.Request.Context(), userID)
	if err != nil {
		respondError(c, err)
		return
	}

	utils.OK(c, utils.MessageOK, dto.UnreadCountResponse{Unread: count})
}

// MarkRead menangani `PATCH /api/v1/notifications/{id}/read`.
func (h *NotificationHandler) MarkRead(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	id, ok := parseIDParam(c)
	if !ok {
		return
	}

	response, err := h.notifications.MarkRead(c.Request.Context(), userID, id)
	if err != nil {
		respondError(c, err)
		return
	}

	utils.OK(c, "Notifikasi ditandai sudah dibaca.", response)
}

// MarkAllRead menangani `POST /api/v1/notifications/read-all`.
func (h *NotificationHandler) MarkAllRead(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}

	count, err := h.notifications.MarkAllRead(c.Request.Context(), userID)
	if err != nil {
		respondError(c, err)
		return
	}

	utils.OK(c, "Semua notifikasi ditandai sudah dibaca.", gin.H{"marked": count})
}

// RegisterDeviceToken menangani `POST /api/v1/device-tokens`.
func (h *NotificationHandler) RegisterDeviceToken(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}

	var req dto.RegisterDeviceTokenRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.ValidationError(c, utils.MessageValidationFailed, bindErrorMap(err))
		return
	}
	if errs := utils.Validate(req); errs != nil {
		utils.ValidationError(c, utils.MessageValidationFailed, errs)
		return
	}

	response, err := h.notifications.RegisterDeviceToken(c.Request.Context(), userID, req)
	if err != nil {
		respondError(c, err)
		return
	}

	utils.OK(c, "Device token berhasil didaftarkan.", response)
}

// UnregisterDeviceToken menangani `DELETE /api/v1/device-tokens`.
func (h *NotificationHandler) UnregisterDeviceToken(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}

	var req dto.UnregisterDeviceTokenRequest
	if c.Request.Body != nil && c.Request.ContentLength != 0 {
		if err := c.ShouldBindJSON(&req); err != nil {
			utils.ValidationError(c, utils.MessageValidationFailed, bindErrorMap(err))
			return
		}
	}
	if errs := utils.Validate(req); errs != nil {
		utils.ValidationError(c, utils.MessageValidationFailed, errs)
		return
	}

	if err := h.notifications.UnregisterDeviceToken(c.Request.Context(), userID, req.Token); err != nil {
		respondError(c, err)
		return
	}

	utils.OK(c, "Device token berhasil dihapus.", nil)
}
