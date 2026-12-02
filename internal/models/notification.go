package models

import (
	"time"

	"gorm.io/datatypes"
)

// Notification memetakan tabel `app_notifications` — riwayat notifikasi in-app
// milik API Go (dibuat & dikelola Go, terpisah dari tabel Laravel).
//
// `event_id` bersifat unik dan dipakai untuk idempotensi webhook dari Laravel
// (meniru pola `Idempotency-Key` pada API_BLUEPRINT_GO.md §6.7).
type Notification struct {
	ID            uint64         `gorm:"column:id;primaryKey" json:"id"`
	UserID        uint64         `gorm:"column:user_id;not null;index" json:"user_id"`
	EventID       string         `gorm:"column:event_id;size:191;not null;uniqueIndex" json:"event_id"`
	Event         string         `gorm:"column:event;size:100" json:"event"`
	Title         string         `gorm:"column:title;size:255" json:"title"`
	Body          string         `gorm:"column:body;type:text" json:"body"`
	ReferenceType *string        `gorm:"column:reference_type;size:50" json:"reference_type"`
	ReferenceID   *uint64        `gorm:"column:reference_id" json:"reference_id"`
	Data          datatypes.JSON `gorm:"column:data" json:"data"`
	ReadAt        *time.Time     `gorm:"column:read_at" json:"read_at"`
	PushedAt      *time.Time     `gorm:"column:pushed_at" json:"pushed_at"`
	PushError     *string        `gorm:"column:push_error;size:255" json:"push_error"`
	CreatedAt     time.Time      `gorm:"column:created_at" json:"created_at"`
	UpdatedAt     time.Time      `gorm:"column:updated_at" json:"updated_at"`
}

// TableName menetapkan nama tabel eksplisit.
func (Notification) TableName() string { return "app_notifications" }

// DeviceToken memetakan tabel `device_tokens` — token FCM per perangkat user
// (Opsi B pada API_BLUEPRINT_GO.md §6.7). Satu token unik; pendaftaran ulang
// hanya memperbarui `user_id`, `platform`, dan `last_seen_at`.
type DeviceToken struct {
	ID         uint64     `gorm:"column:id;primaryKey" json:"id"`
	UserID     uint64     `gorm:"column:user_id;not null;index" json:"user_id"`
	Platform   string     `gorm:"column:platform;size:20;not null;default:android" json:"platform"`
	Token      string     `gorm:"column:token;size:255;not null;uniqueIndex" json:"token"`
	LastSeenAt *time.Time `gorm:"column:last_seen_at" json:"last_seen_at"`
	CreatedAt  time.Time  `gorm:"column:created_at" json:"created_at"`
	UpdatedAt  time.Time  `gorm:"column:updated_at" json:"updated_at"`
}

// TableName menetapkan nama tabel eksplisit.
func (DeviceToken) TableName() string { return "device_tokens" }
