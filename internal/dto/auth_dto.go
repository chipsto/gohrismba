package dto

import (
	"time"

	"mbahris-api/internal/models"
)

// -----------------------------------------------------------------------------
// Request
// -----------------------------------------------------------------------------

// LoginRequest adalah body `POST /api/v1/auth/login`.
//
// Meniru LoginRequest Laravel (rules: username required,string;
// password required,string) — password TIDAK dibatasi panjang minimum.
type LoginRequest struct {
	Username   string `json:"username" validate:"required,max=255"`
	Password   string `json:"password" validate:"required"`
	DeviceName string `json:"device_name" validate:"omitempty,max=255"`
}

// RefreshRequest adalah body `POST /api/v1/auth/refresh`.
type RefreshRequest struct {
	RefreshToken string `json:"refresh_token" validate:"required"`
}

// LogoutRequest adalah body `POST /api/v1/auth/logout` (opsional).
type LogoutRequest struct {
	RefreshToken string `json:"refresh_token" validate:"omitempty"`
}

// -----------------------------------------------------------------------------
// Response
// -----------------------------------------------------------------------------

// AuthResponse dikembalikan oleh login (mengandung data user).
type AuthResponse struct {
	AccessToken  string        `json:"access_token"`
	RefreshToken string        `json:"refresh_token"`
	TokenType    string        `json:"token_type"`
	ExpiresIn    int64         `json:"expires_in"`
	User         *UserResponse `json:"user,omitempty"`
}

// RefreshResponse dikembalikan oleh refresh (rotasi token).
type RefreshResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int64  `json:"expires_in"`
}

// UserResponse adalah representasi user untuk konsumen Android
// (API_BLUEPRINT_GO.md §5.1).
type UserResponse struct {
	ID          uint64            `json:"id"`
	Name        string            `json:"name"`
	Username    *string           `json:"username"`
	Email       *string           `json:"email"`
	Position    *string           `json:"position"`
	Phone       *string           `json:"phone"`
	IsActive    bool              `json:"is_active"`
	LastLoginAt *time.Time        `json:"last_login_at"`
	Roles       []string          `json:"roles"`
	Permissions []string          `json:"permissions"`
	Division    *DivisionBrief    `json:"division"`
	SubDivision *SubDivisionBrief `json:"sub_division"`
	CreatedAt   time.Time         `json:"created_at"`
}

// DivisionBrief adalah ringkasan divisi.
type DivisionBrief struct {
	ID   uint64 `json:"id"`
	Name string `json:"name"`
	Code string `json:"code"`
}

// SubDivisionBrief adalah ringkasan sub divisi.
type SubDivisionBrief struct {
	ID         uint64 `json:"id"`
	DivisionID uint64 `json:"division_id"`
	Name       string `json:"name"`
	Code       string `json:"code"`
}

// NewUserResponse memetakan model User (+ daftar peran) ke DTO response.
func NewUserResponse(user *models.User, roles []string) *UserResponse {
	if user == nil {
		return nil
	}

	if roles == nil {
		roles = []string{}
	}

	resp := &UserResponse{
		ID:          user.ID,
		Name:        user.Name,
		Username:    user.Username,
		Email:       user.Email,
		Position:    user.Position,
		Phone:       user.Phone,
		IsActive:    user.IsActive,
		LastLoginAt: user.LastLoginAt,
		Roles:       roles,
		// Permissions belum diresolusi (Spatie permissions) pada fase ini;
		// dipertahankan sebagai array kosong agar kontrak Android stabil.
		Permissions: []string{},
		CreatedAt:   user.CreatedAt,
	}

	if user.Division != nil {
		resp.Division = &DivisionBrief{
			ID:   user.Division.ID,
			Name: user.Division.Name,
			Code: user.Division.Code,
		}
	}
	if user.SubDivision != nil {
		resp.SubDivision = &SubDivisionBrief{
			ID:         user.SubDivision.ID,
			DivisionID: user.SubDivision.DivisionID,
			Name:       user.SubDivision.Name,
			Code:       user.SubDivision.Code,
		}
	}

	return resp
}
