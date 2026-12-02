package models

import "time"

// PasswordResetToken memetakan tabel `password_reset_tokens`.
//
// Kolom: email (PK), token (bcrypt hash dari token asli), created_at.
// Token asli hanya dikirim ke pengguna (tautan reset) dan tidak pernah
// disimpan dalam bentuk plain-text, sama seperti Laravel DatabaseTokenRepository.
type PasswordResetToken struct {
	Email     string     `gorm:"column:email;size:255;primaryKey" json:"email"`
	Token     string     `gorm:"column:token;size:255;not null" json:"-"`
	CreatedAt *time.Time `gorm:"column:created_at" json:"created_at"`
}

// TableName menetapkan nama tabel eksplisit.
func (PasswordResetToken) TableName() string { return "password_reset_tokens" }
