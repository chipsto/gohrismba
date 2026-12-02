package repository

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"

	"mbahris-api/internal/models"
)

// PasswordResetRepository adalah kontrak akses data untuk tabel
// `password_reset_tokens` (satu baris per email, seperti Laravel).
type PasswordResetRepository interface {
	// FindByEmail mengambil token reset milik email tertentu.
	FindByEmail(ctx context.Context, email string) (*models.PasswordResetToken, error)
	// Upsert mengganti token milik email (hapus lalu simpan), meniru
	// DatabaseTokenRepository::create() di Laravel.
	Upsert(ctx context.Context, email, hashedToken string, createdAt time.Time) error
	// Delete menghapus token milik email (setelah reset berhasil).
	Delete(ctx context.Context, email string) error
}

type passwordResetRepository struct {
	db *gorm.DB
}

// NewPasswordResetRepository membuat implementasi berbasis GORM.
func NewPasswordResetRepository(db *gorm.DB) PasswordResetRepository {
	return &passwordResetRepository{db: db}
}

// FindByEmail mengambil baris token berdasarkan primary key `email`.
func (r *passwordResetRepository) FindByEmail(ctx context.Context, email string) (*models.PasswordResetToken, error) {
	var record models.PasswordResetToken
	err := r.db.WithContext(ctx).
		Where("email = ?", email).
		First(&record).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &record, nil
}

// Upsert menghapus token lama lalu menyimpan yang baru dalam satu transaksi,
// sehingga hanya ada satu token aktif per email.
func (r *passwordResetRepository) Upsert(ctx context.Context, email, hashedToken string, createdAt time.Time) error {
	record := models.PasswordResetToken{
		Email:     email,
		Token:     hashedToken,
		CreatedAt: &createdAt,
	}

	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("email = ?", email).Delete(&models.PasswordResetToken{}).Error; err != nil {
			return err
		}
		return tx.Create(&record).Error
	})
}

// Delete menghapus token milik email.
func (r *passwordResetRepository) Delete(ctx context.Context, email string) error {
	return r.db.WithContext(ctx).
		Where("email = ?", email).
		Delete(&models.PasswordResetToken{}).Error
}
