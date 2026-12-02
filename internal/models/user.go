// Package models memetakan tabel database existing milik Laravel ke struct GORM.
//
// Aturan (API_BLUEPRINT_GO.md §2.3):
//   - Nama tabel & kolom tetap snake_case.
//   - Tidak ada soft delete (skema Laravel tidak memakai `deleted_at`).
//   - Timestamp memakai kolom created_at / updated_at.
//   - Field password tidak pernah diekspos ke JSON (tag `json:"-"`).
package models

import "time"

// User memetakan tabel `users`.
type User struct {
	ID              uint64     `gorm:"column:id;primaryKey" json:"id"`
	Name            string     `gorm:"column:name;size:255;not null" json:"name"`
	Username        *string    `gorm:"column:username;size:255;uniqueIndex" json:"username"`
	Email           *string    `gorm:"column:email;size:255;uniqueIndex" json:"email"`
	EmailVerifiedAt *time.Time `gorm:"column:email_verified_at" json:"email_verified_at"`
	DivisionID      *uint64    `gorm:"column:division_id;index" json:"division_id"`
	SubDivisionID   *uint64    `gorm:"column:sub_division_id;index" json:"sub_division_id"`
	Position        *string    `gorm:"column:position;size:255" json:"position"`
	Phone           *string    `gorm:"column:phone;size:30" json:"phone"`
	IsActive        bool       `gorm:"column:is_active;default:true;index" json:"is_active"`
	LastLoginAt     *time.Time `gorm:"column:last_login_at" json:"last_login_at"`
	Password        string     `gorm:"column:password;size:255;not null" json:"-"`
	RememberToken   *string    `gorm:"column:remember_token;size:100" json:"-"`
	CreatedAt       time.Time  `gorm:"column:created_at" json:"created_at"`
	UpdatedAt       time.Time  `gorm:"column:updated_at" json:"updated_at"`

	// Relasi (tidak di-auto-migrate; hanya untuk preload query).
	Division    *Division    `gorm:"foreignKey:DivisionID;references:ID" json:"division,omitempty"`
	SubDivision *SubDivision `gorm:"foreignKey:SubDivisionID;references:ID" json:"sub_division,omitempty"`
}

// TableName menetapkan nama tabel eksplisit.
func (User) TableName() string { return "users" }
