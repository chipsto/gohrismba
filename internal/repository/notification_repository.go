package repository

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"mbahris-api/internal/models"
	"mbahris-api/pkg/pagination"
)

// NotificationRepository adalah kontrak akses data fitur notifikasi
// (tabel Go-owned `app_notifications` & `device_tokens`).
type NotificationRepository interface {
	// Riwayat notifikasi
	Create(ctx context.Context, notification *models.Notification) error
	FindByEventID(ctx context.Context, eventID string) (*models.Notification, error)
	FindByIDForUser(ctx context.Context, userID, id uint64) (*models.Notification, error)
	ListForUser(ctx context.Context, userID uint64, unreadOnly bool, params pagination.Params) ([]models.Notification, int64, error)
	CountUnread(ctx context.Context, userID uint64) (int64, error)
	// MarkRead menandai satu notifikasi milik user sebagai dibaca. Bool = ditemukan.
	MarkRead(ctx context.Context, userID, id uint64, at time.Time) (bool, error)
	// MarkAllRead menandai seluruh notifikasi user sebagai dibaca; mengembalikan jumlah baris.
	MarkAllRead(ctx context.Context, userID uint64, at time.Time) (int64, error)
	// UpdatePushStatus mencatat hasil pengiriman push (best-effort).
	UpdatePushStatus(ctx context.Context, id uint64, pushedAt *time.Time, pushError *string) error

	// Device token FCM
	UpsertDeviceToken(ctx context.Context, token *models.DeviceToken) error
	TokensForUser(ctx context.Context, userID uint64) ([]models.DeviceToken, error)
	DeleteDeviceToken(ctx context.Context, userID uint64, token string) (int64, error)
	DeleteDeviceTokenByToken(ctx context.Context, token string) error
}

type notificationRepository struct {
	db *gorm.DB
}

// NewNotificationRepository membuat implementasi NotificationRepository berbasis GORM.
func NewNotificationRepository(db *gorm.DB) NotificationRepository {
	return &notificationRepository{db: db}
}

func (r *notificationRepository) Create(ctx context.Context, notification *models.Notification) error {
	return r.db.WithContext(ctx).Create(notification).Error
}

func (r *notificationRepository) FindByEventID(ctx context.Context, eventID string) (*models.Notification, error) {
	var notification models.Notification
	err := r.db.WithContext(ctx).Where("event_id = ?", eventID).First(&notification).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &notification, nil
}

func (r *notificationRepository) FindByIDForUser(ctx context.Context, userID, id uint64) (*models.Notification, error) {
	var notification models.Notification
	err := r.db.WithContext(ctx).
		Where("id = ? AND user_id = ?", id, userID).
		First(&notification).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &notification, nil
}

func (r *notificationRepository) ListForUser(ctx context.Context, userID uint64, unreadOnly bool, params pagination.Params) ([]models.Notification, int64, error) {
	query := r.db.WithContext(ctx).Model(&models.Notification{}).Where("user_id = ?", userID)
	if unreadOnly {
		query = query.Where("read_at IS NULL")
	}

	var total int64
	if err := query.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}

	rows := []models.Notification{}
	err := query.
		Order("created_at DESC, id DESC").
		Offset(params.Offset()).
		Limit(params.Limit()).
		Find(&rows).Error
	if err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

func (r *notificationRepository) CountUnread(ctx context.Context, userID uint64) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).
		Model(&models.Notification{}).
		Where("user_id = ? AND read_at IS NULL", userID).
		Count(&count).Error
	return count, err
}

func (r *notificationRepository) MarkRead(ctx context.Context, userID, id uint64, at time.Time) (bool, error) {
	result := r.db.WithContext(ctx).
		Model(&models.Notification{}).
		Where("id = ? AND user_id = ? AND read_at IS NULL", id, userID).
		Update("read_at", at)
	if result.Error != nil {
		return false, result.Error
	}
	return result.RowsAffected > 0, nil
}

func (r *notificationRepository) MarkAllRead(ctx context.Context, userID uint64, at time.Time) (int64, error) {
	result := r.db.WithContext(ctx).
		Model(&models.Notification{}).
		Where("user_id = ? AND read_at IS NULL", userID).
		Update("read_at", at)
	return result.RowsAffected, result.Error
}

func (r *notificationRepository) UpdatePushStatus(ctx context.Context, id uint64, pushedAt *time.Time, pushError *string) error {
	return r.db.WithContext(ctx).
		Model(&models.Notification{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"pushed_at":  pushedAt,
			"push_error": pushError,
		}).Error
}

func (r *notificationRepository) UpsertDeviceToken(ctx context.Context, token *models.DeviceToken) error {
	// Token unik: pendaftaran ulang memperbarui pemilik & waktu terakhir dilihat.
	return r.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "token"}},
		DoUpdates: clause.AssignmentColumns([]string{"user_id", "platform", "last_seen_at", "updated_at"}),
	}).Create(token).Error
}

func (r *notificationRepository) TokensForUser(ctx context.Context, userID uint64) ([]models.DeviceToken, error) {
	tokens := []models.DeviceToken{}
	err := r.db.WithContext(ctx).
		Where("user_id = ?", userID).
		Order("id DESC").
		Find(&tokens).Error
	return tokens, err
}

func (r *notificationRepository) DeleteDeviceToken(ctx context.Context, userID uint64, token string) (int64, error) {
	result := r.db.WithContext(ctx).
		Where("user_id = ? AND token = ?", userID, token).
		Delete(&models.DeviceToken{})
	return result.RowsAffected, result.Error
}

func (r *notificationRepository) DeleteDeviceTokenByToken(ctx context.Context, token string) error {
	return r.db.WithContext(ctx).
		Where("token = ?", token).
		Delete(&models.DeviceToken{}).Error
}
