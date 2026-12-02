package dto

import (
	"encoding/json"
	"time"

	"mbahris-api/internal/models"
)

// -----------------------------------------------------------------------------
// Webhook dari Laravel (API_BLUEPRINT_GO.md §6.7)
// -----------------------------------------------------------------------------

// WebhookNotificationRequest adalah body `POST /api/v1/internal/notifications`
// yang dikirim Laravel (App\Services\Notification\AppNotificationService).
type WebhookNotificationRequest struct {
	EventID   string            `json:"event_id"`
	Event     string            `json:"event" validate:"required,max=100"`
	Reference *WebhookReference `json:"reference"`
	Recipient WebhookRecipient  `json:"recipient"`
	Title     string            `json:"title" validate:"required,max=255"`
	Body      string            `json:"body"`
	Data      map[string]any    `json:"data"`
}

// WebhookReference adalah referensi entitas sumber (mis. leave_request).
type WebhookReference struct {
	Type string `json:"type" validate:"omitempty,max=50"`
	ID   uint64 `json:"id"`
}

// WebhookRecipient adalah identitas penerima. Minimal salah satu dari
// `user_id`, `username`, atau `email` harus terisi.
type WebhookRecipient struct {
	UserID   uint64 `json:"user_id"`
	NIP      string `json:"nip"`
	Username string `json:"username"`
	Email    string `json:"email"`
}

// Identifiable menandakan penerima dapat diresolusi (punya user_id/username/email).
func (r WebhookRecipient) Identifiable() bool {
	return r.UserID > 0 || r.Username != "" || r.Email != ""
}

// -----------------------------------------------------------------------------
// Android (in-app)
// -----------------------------------------------------------------------------

// NotificationListQuery adalah query `GET /api/v1/notifications`.
type NotificationListQuery struct {
	Status  string `form:"status"` // all | unread | read
	Unread  bool   `form:"unread"`
	Page    int    `form:"page"`
	PerPage int    `form:"per_page"`
}

// UnreadOnly menentukan filter hanya-notifikasi-belum-dibaca.
func (q NotificationListQuery) UnreadOnly() bool {
	return q.Unread || q.Status == "unread"
}

// RegisterDeviceTokenRequest adalah body `POST /api/v1/device-tokens`.
type RegisterDeviceTokenRequest struct {
	Token    string `json:"token" validate:"required,max=255"`
	Platform string `json:"platform" validate:"omitempty,oneof=android ios web"`
}

// UnregisterDeviceTokenRequest adalah body `DELETE /api/v1/device-tokens`.
type UnregisterDeviceTokenRequest struct {
	Token string `json:"token" validate:"required,max=255"`
}

// NotificationResponse adalah representasi satu notifikasi untuk Android.
type NotificationResponse struct {
	ID            uint64         `json:"id"`
	Event         string         `json:"event"`
	EventID       string         `json:"event_id"`
	Title         string         `json:"title"`
	Body          string         `json:"body"`
	ReferenceType *string        `json:"reference_type"`
	ReferenceID   *uint64        `json:"reference_id"`
	Data          map[string]any `json:"data"`
	Read          bool           `json:"read"`
	ReadAt        *string        `json:"read_at"`
	CreatedAt     string         `json:"created_at"`
}

// DeviceTokenResponse adalah representasi device token terdaftar.
type DeviceTokenResponse struct {
	ID         uint64  `json:"id"`
	Platform   string  `json:"platform"`
	Token      string  `json:"token"`
	LastSeenAt *string `json:"last_seen_at"`
}

// UnreadCountResponse adalah data `GET /api/v1/notifications/unread-count`.
type UnreadCountResponse struct {
	Unread int64 `json:"unread"`
}

// NewNotificationResponse memetakan model Notification ke DTO.
func NewNotificationResponse(notification *models.Notification) NotificationResponse {
	if notification == nil {
		return NotificationResponse{}
	}

	response := NotificationResponse{
		ID:            notification.ID,
		Event:         notification.Event,
		EventID:       notification.EventID,
		Title:         notification.Title,
		Body:          notification.Body,
		ReferenceType: notification.ReferenceType,
		ReferenceID:   notification.ReferenceID,
		Data:          decodeJSONMap(notification.Data),
		Read:          notification.ReadAt != nil,
		ReadAt:        isoPtr(notification.ReadAt),
		CreatedAt:     notification.CreatedAt.Format(time.RFC3339),
	}
	return response
}

// NewDeviceTokenResponse memetakan model DeviceToken ke DTO.
func NewDeviceTokenResponse(token *models.DeviceToken) DeviceTokenResponse {
	if token == nil {
		return DeviceTokenResponse{}
	}
	return DeviceTokenResponse{
		ID:         token.ID,
		Platform:   token.Platform,
		Token:      token.Token,
		LastSeenAt: isoPtr(token.LastSeenAt),
	}
}

// decodeJSONMap mengubah kolom JSON menjadi map[string]any (aman untuk hasil kosong).
func decodeJSONMap(raw []byte) map[string]any {
	if len(raw) == 0 {
		return map[string]any{}
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil || out == nil {
		return map[string]any{}
	}
	return out
}
