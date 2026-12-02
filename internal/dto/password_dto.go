package dto

// -----------------------------------------------------------------------------
// Request: modul Password (API_BLUEPRINT_GO.md §5.1)
// -----------------------------------------------------------------------------

// ChangePasswordRequest adalah body `PUT /api/v1/auth/password`.
//
// Meniru PasswordController@update Laravel:
//   - current_password : required + harus cocok dengan password user saat ini
//   - password         : required + Password::defaults() (min 8) + dikonfirmasi
type ChangePasswordRequest struct {
	CurrentPassword string `json:"current_password" validate:"required"`
	Password        string `json:"password" validate:"required,min=8,eqfield=PasswordConfirmation"`
	// Konfirmasi dibandingkan melalui tag eqfield pada field Password sehingga
	// pesan error muncul pada key `password` — sama seperti rule `confirmed`.
	PasswordConfirmation string `json:"password_confirmation"`
}

// ForgotPasswordRequest adalah body `POST /api/v1/auth/forgot-password`.
type ForgotPasswordRequest struct {
	Email string `json:"email" validate:"required,email"`
}

// ResetPasswordRequest adalah body `POST /api/v1/auth/reset-password`.
//
// Meniru NewPasswordController@store Laravel:
// token required; email required,email; password required,confirmed,Password::defaults().
type ResetPasswordRequest struct {
	Token                string `json:"token" validate:"required"`
	Email                string `json:"email" validate:"required,email"`
	Password             string `json:"password" validate:"required,min=8,eqfield=PasswordConfirmation"`
	PasswordConfirmation string `json:"password_confirmation"`
}
