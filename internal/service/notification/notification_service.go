package notification

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"gorm.io/datatypes"

	"mbahris-api/internal/dto"
	"mbahris-api/internal/models"
	"mbahris-api/internal/repository"
	"mbahris-api/pkg/apperror"
	"mbahris-api/pkg/pagination"
)

// NotificationService menampung aturan bisnis fitur notifikasi (API_BLUEPRINT_GO.md §6.7).
type NotificationService interface {
	// Receive menerima notifikasi dari Laravel (idempotent via event_id).
	// Bool kedua bernilai true bila event sudah pernah diterima (duplikat).
	Receive(ctx context.Context, req dto.WebhookNotificationRequest, headerEventID string) (*dto.NotificationResponse, bool, error)

	List(ctx context.Context, userID uint64, query dto.NotificationListQuery) ([]dto.NotificationResponse, int64, error)
	UnreadCount(ctx context.Context, userID uint64) (int64, error)
	MarkRead(ctx context.Context, userID, id uint64) (*dto.NotificationResponse, error)
	MarkAllRead(ctx context.Context, userID uint64) (int64, error)

	RegisterDeviceToken(ctx context.Context, userID uint64, req dto.RegisterDeviceTokenRequest) (*dto.DeviceTokenResponse, error)
	UnregisterDeviceToken(ctx context.Context, userID uint64, token string) error
}

// ServiceConfig menampung dependensi NotificationService.
type ServiceConfig struct {
	Notifications repository.NotificationRepository
	Users         repository.UserRepository
	Push          PushSender
}

type service struct {
	notifications repository.NotificationRepository
	users         repository.UserRepository
	push          PushSender
}

// NewService membuat NotificationService.
func NewService(cfg ServiceConfig) NotificationService {
	return &service{
		notifications: cfg.Notifications,
		users:         cfg.Users,
		push:          cfg.Push,
	}
}

// Receive menyimpan notifikasi yang dikirim Laravel lalu mengirim push (best-effort).
func (s *service) Receive(ctx context.Context, req dto.WebhookNotificationRequest, headerEventID string) (*dto.NotificationResponse, bool, error) {
	eventID := strings.TrimSpace(req.EventID)
	if eventID == "" {
		eventID = strings.TrimSpace(headerEventID)
	}
	if eventID == "" {
		return nil, false, apperror.Validation(map[string][]string{
			"event_id": {"event_id wajib diisi (body `event_id` atau header `Idempotency-Key`)."},
		})
	}

	// Idempotensi: event_id yang sudah diterima tidak diproses ulang.
	if existing, err := s.notifications.FindByEventID(ctx, eventID); err == nil {
		response := dto.NewNotificationResponse(existing)
		return &response, true, nil
	} else if !errors.Is(err, repository.ErrNotFound) {
		return nil, false, apperror.Internal(err)
	}

	userID, err := s.resolveRecipient(ctx, req.Recipient)
	if err != nil {
		return nil, false, err
	}

	notification := &models.Notification{
		UserID:  userID,
		EventID: eventID,
		Event:   strings.TrimSpace(req.Event),
		Title:   strings.TrimSpace(req.Title),
		Body:    strings.TrimSpace(req.Body),
		Data:    encodeJSON(req.Data),
	}
	if req.Reference != nil {
		if refType := strings.TrimSpace(req.Reference.Type); refType != "" {
			notification.ReferenceType = &refType
		}
		if req.Reference.ID > 0 {
			refID := req.Reference.ID
			notification.ReferenceID = &refID
		}
	}

	if err := s.notifications.Create(ctx, notification); err != nil {
		// Kemungkinan balapan event_id → perlakukan sebagai duplikat.
		if existing, findErr := s.notifications.FindByEventID(ctx, eventID); findErr == nil {
			response := dto.NewNotificationResponse(existing)
			return &response, true, nil
		}
		return nil, false, apperror.Internal(err)
	}

	// Pengiriman push best-effort: kegagalan push tidak menggagalkan penerimaan.
	s.dispatchPush(ctx, notification)

	response := dto.NewNotificationResponse(notification)
	return &response, false, nil
}

// resolveRecipient menentukan user id penerima dari user_id/username/email.
func (s *service) resolveRecipient(ctx context.Context, recipient dto.WebhookRecipient) (uint64, error) {
	if recipient.UserID > 0 {
		if _, err := s.users.FindByID(ctx, recipient.UserID); err == nil {
			return recipient.UserID, nil
		} else if !errors.Is(err, repository.ErrNotFound) {
			return 0, apperror.Internal(err)
		}
	}

	if username := strings.TrimSpace(recipient.Username); username != "" {
		if user, err := s.users.FindByUsername(ctx, username); err == nil {
			return user.ID, nil
		} else if !errors.Is(err, repository.ErrNotFound) {
			return 0, apperror.Internal(err)
		}
	}

	if email := strings.TrimSpace(recipient.Email); email != "" {
		if user, err := s.users.FindByEmail(ctx, strings.ToLower(email)); err == nil {
			return user.ID, nil
		} else if !errors.Is(err, repository.ErrNotFound) {
			return 0, apperror.Internal(err)
		}
	}

	return 0, apperror.Validation(map[string][]string{
		"recipient": {"penerima tidak dapat diresolusi: user_id/username/email tidak ditemukan."},
	})
}

// dispatchPush mengirim push ke seluruh device token milik penerima (best-effort).
func (s *service) dispatchPush(ctx context.Context, notification *models.Notification) {
	if s.push == nil {
		return
	}

	tokens, err := s.notifications.TokensForUser(ctx, notification.UserID)
	if err != nil {
		slog.Warn("notifikasi: gagal memuat device token", "user_id", notification.UserID, "error", err)
		return
	}
	if len(tokens) == 0 {
		return
	}

	message := PushMessage{
		Title: notification.Title,
		Body:  notification.Body,
		Data:  stringifyData(notification.Data),
	}

	var deliveredAt *time.Time
	var lastErr string

	for _, device := range tokens {
		result := s.push.Send(ctx, device.Token, message)

		if result.Unregistered {
			// Token tidak valid lagi → hapus agar tidak dikirim berulang.
			if delErr := s.notifications.DeleteDeviceTokenByToken(ctx, device.Token); delErr != nil {
				slog.Warn("notifikasi: gagal menghapus token usang", "token_suffix", tokenSuffix(device.Token), "error", delErr)
			}
			continue
		}
		if result.Delivered {
			now := time.Now()
			deliveredAt = &now
		} else if result.Err != nil {
			lastErr = result.Err.Error()
			slog.Warn("notifikasi: gagal mengirim push", "user_id", notification.UserID, "error", result.Err)
		}
	}

	var pushError *string
	if deliveredAt == nil && lastErr != "" {
		pushError = &lastErr
	}
	if err := s.notifications.UpdatePushStatus(ctx, notification.ID, deliveredAt, pushError); err != nil {
		slog.Warn("notifikasi: gagal menyimpan status push", "id", notification.ID, "error", err)
	}
	notification.PushedAt = deliveredAt
	notification.PushError = pushError
}

// List mengembalikan riwayat notifikasi user (filter belum-dibaca + pagination).
func (s *service) List(ctx context.Context, userID uint64, query dto.NotificationListQuery) ([]dto.NotificationResponse, int64, error) {
	params := pagination.New(query.Page, query.PerPage)

	rows, total, err := s.notifications.ListForUser(ctx, userID, query.UnreadOnly(), params)
	if err != nil {
		return nil, 0, apperror.Internal(err)
	}

	items := make([]dto.NotificationResponse, 0, len(rows))
	for i := range rows {
		items = append(items, dto.NewNotificationResponse(&rows[i]))
	}
	return items, total, nil
}

// UnreadCount mengembalikan jumlah notifikasi belum dibaca.
func (s *service) UnreadCount(ctx context.Context, userID uint64) (int64, error) {
	count, err := s.notifications.CountUnread(ctx, userID)
	if err != nil {
		return 0, apperror.Internal(err)
	}
	return count, nil
}

// MarkRead menandai satu notifikasi milik user sebagai dibaca.
func (s *service) MarkRead(ctx context.Context, userID, id uint64) (*dto.NotificationResponse, error) {
	notification, err := s.notifications.FindByIDForUser(ctx, userID, id)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, apperror.NotFound("Notifikasi tidak ditemukan.")
		}
		return nil, apperror.Internal(err)
	}

	if notification.ReadAt == nil {
		if _, err := s.notifications.MarkRead(ctx, userID, id, time.Now()); err != nil {
			return nil, apperror.Internal(err)
		}
	}

	fresh, err := s.notifications.FindByIDForUser(ctx, userID, id)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	response := dto.NewNotificationResponse(fresh)
	return &response, nil
}

// MarkAllRead menandai seluruh notifikasi user sebagai dibaca.
func (s *service) MarkAllRead(ctx context.Context, userID uint64) (int64, error) {
	count, err := s.notifications.MarkAllRead(ctx, userID, time.Now())
	if err != nil {
		return 0, apperror.Internal(err)
	}
	return count, nil
}

// RegisterDeviceToken mendaftarkan (atau menyegarkan) token FCM milik user.
func (s *service) RegisterDeviceToken(ctx context.Context, userID uint64, req dto.RegisterDeviceTokenRequest) (*dto.DeviceTokenResponse, error) {
	platform := strings.ToLower(strings.TrimSpace(req.Platform))
	if platform == "" {
		platform = "android"
	}

	now := time.Now()
	token := &models.DeviceToken{
		UserID:     userID,
		Platform:   platform,
		Token:      strings.TrimSpace(req.Token),
		LastSeenAt: &now,
	}
	if err := s.notifications.UpsertDeviceToken(ctx, token); err != nil {
		return nil, apperror.Internal(err)
	}

	// Ambil kembali untuk memperoleh id (upsert bisa memperbarui baris lama).
	if tokens, err := s.notifications.TokensForUser(ctx, userID); err == nil {
		for i := range tokens {
			if tokens[i].Token == token.Token {
				response := dto.NewDeviceTokenResponse(&tokens[i])
				return &response, nil
			}
		}
	}

	response := dto.NewDeviceTokenResponse(token)
	return &response, nil
}

// UnregisterDeviceToken menghapus token FCM milik user (mis. saat logout).
func (s *service) UnregisterDeviceToken(ctx context.Context, userID uint64, token string) error {
	token = strings.TrimSpace(token)
	if token == "" {
		return apperror.Validation(map[string][]string{"token": {"token wajib diisi."}})
	}
	if _, err := s.notifications.DeleteDeviceToken(ctx, userID, token); err != nil {
		return apperror.Internal(err)
	}
	return nil
}

// encodeJSON mengubah map menjadi datatypes.JSON (aman untuk nilai kosong).
func encodeJSON(data map[string]any) datatypes.JSON {
	if len(data) == 0 {
		return datatypes.JSON([]byte("{}"))
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return datatypes.JSON([]byte("{}"))
	}
	return datatypes.JSON(raw)
}

// stringifyData mengubah kolom JSON menjadi map[string]string untuk FCM
// (FCM mewajibkan seluruh nilai data berupa string).
func stringifyData(raw datatypes.JSON) map[string]string {
	if len(raw) == 0 {
		return nil
	}
	var parsed map[string]any
	if err := json.Unmarshal(raw, &parsed); err != nil || len(parsed) == 0 {
		return nil
	}

	out := make(map[string]string, len(parsed))
	for key, value := range parsed {
		out[key] = stringifyValue(value)
	}
	return out
}

// stringifyValue mengubah nilai JSON tunggal menjadi string.
func stringifyValue(value any) string {
	switch v := value.(type) {
	case nil:
		return ""
	case string:
		return v
	case bool:
		if v {
			return "true"
		}
		return "false"
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	default:
		raw, err := json.Marshal(v)
		if err != nil {
			return fmt.Sprintf("%v", v)
		}
		return string(raw)
	}
}
