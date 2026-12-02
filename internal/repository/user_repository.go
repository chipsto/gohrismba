package repository

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"

	"mbahris-api/internal/models"
)

// ErrNotFound dikembalikan bila data tidak ditemukan, agar lapisan service tidak
// bergantung langsung pada error ORM.
var ErrNotFound = errors.New("repository: data tidak ditemukan")

// UserRepository adalah kontrak akses data untuk tabel `users`.
type UserRepository interface {
	FindByUsername(ctx context.Context, username string) (*models.User, error)
	FindByEmail(ctx context.Context, email string) (*models.User, error)
	FindByID(ctx context.Context, id uint64) (*models.User, error)
	UpdateLastLogin(ctx context.Context, id uint64, at time.Time) error
	UpdatePassword(ctx context.Context, id uint64, hashedPassword string) error
	ResetPassword(ctx context.Context, id uint64, hashedPassword, rememberToken string) error
	RoleNames(ctx context.Context, userID uint64) ([]string, error)
}

type userRepository struct {
	db *gorm.DB
}

// NewUserRepository membuat implementasi UserRepository berbasis GORM.
func NewUserRepository(db *gorm.DB) UserRepository {
	return &userRepository{db: db}
}

// FindByUsername mencari user berdasarkan username (unik, dipakai login).
func (r *userRepository) FindByUsername(ctx context.Context, username string) (*models.User, error) {
	var user models.User
	err := r.db.WithContext(ctx).
		Where("username = ?", username).
		First(&user).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &user, nil
}

// FindByEmail mencari user berdasarkan email (unik, opsional; dipakai reset password).
func (r *userRepository) FindByEmail(ctx context.Context, email string) (*models.User, error) {
	var user models.User
	err := r.db.WithContext(ctx).
		Where("email = ?", email).
		First(&user).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &user, nil
}

// FindByID mencari user beserta relasi divisi & sub divisi.
func (r *userRepository) FindByID(ctx context.Context, id uint64) (*models.User, error) {
	var user models.User
	err := r.db.WithContext(ctx).
		Preload("Division").
		Preload("SubDivision").
		First(&user, id).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &user, nil
}

// UpdateLastLogin memperbarui kolom `last_login_at` tanpa menyentuh `updated_at`
// (memakai UpdateColumn agar tidak mengubah updated_at milik Laravel).
func (r *userRepository) UpdateLastLogin(ctx context.Context, id uint64, at time.Time) error {
	return r.db.WithContext(ctx).
		Model(&models.User{}).
		Where("id = ?", id).
		UpdateColumn("last_login_at", at).Error
}

// RoleNames mengambil daftar peran (Spatie) milik user.
func (r *userRepository) RoleNames(ctx context.Context, userID uint64) ([]string, error) {
	return models.UserRoleNames(r.db.WithContext(ctx), userID)
}

// UpdatePassword memperbarui kolom password (dipakai PUT /auth/password).
//
// Memakai Updates (bukan UpdateColumn) agar `updated_at` ikut diperbarui,
// sama seperti $user->update([...]) pada Laravel PasswordController@update.
func (r *userRepository) UpdatePassword(ctx context.Context, id uint64, hashedPassword string) error {
	return r.db.WithContext(ctx).
		Model(&models.User{}).
		Where("id = ?", id).
		Updates(map[string]any{"password": hashedPassword}).Error
}

// ResetPassword memperbarui password sekaligus `remember_token`.
//
// Meniru NewPasswordController@store Laravel:
// password => Hash::make(...), remember_token => Str::random(60).
func (r *userRepository) ResetPassword(ctx context.Context, id uint64, hashedPassword, rememberToken string) error {
	return r.db.WithContext(ctx).
		Model(&models.User{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"password":       hashedPassword,
			"remember_token": rememberToken,
		}).Error
}
