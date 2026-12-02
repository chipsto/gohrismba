package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"mbahris-api/internal/dto"
	"mbahris-api/internal/repository"
	"mbahris-api/pkg/apperror"
	"mbahris-api/pkg/hash"
	"mbahris-api/pkg/jwt"
)

const (
	tokenTypeBearer = "Bearer"

	errInvalidCredentials  = "Nama pengguna atau password salah."
	errAccountInactive     = "Akun Anda tidak aktif. Silakan hubungi administrator."
	errInvalidRefreshToken = "Refresh token tidak valid atau telah kadaluarsa."
	errUserNotFound        = "Pengguna tidak ditemukan."

	errCurrentPasswordWrong = "Password yang diberikan tidak sesuai."
	errInvalidResetToken    = "Token reset password tidak valid atau telah kadaluarsa."
	errResetThrottled       = "Terlalu banyak permintaan reset password. Silakan coba lagi nanti."
)

// AuthService menampung aturan bisnis autentikasi & password
// (API_BLUEPRINT_GO.md §5.1).
type AuthService interface {
	Login(ctx context.Context, req dto.LoginRequest) (*dto.AuthResponse, error)
	Refresh(ctx context.Context, refreshToken string) (*dto.RefreshResponse, error)
	Me(ctx context.Context, userID uint64) (*dto.UserResponse, error)
	Logout(ctx context.Context, userID uint64, refreshToken string) error

	ChangePassword(ctx context.Context, userID uint64, req dto.ChangePasswordRequest) error
	ForgotPassword(ctx context.Context, req dto.ForgotPasswordRequest) error
	ResetPassword(ctx context.Context, req dto.ResetPasswordRequest) error
}

// PasswordPolicy menampung kebijakan password (nilai berasal dari config yang
// meniru config/auth.php Laravel).
type PasswordPolicy struct {
	MinLength     int
	ResetExpire   time.Duration
	ResetThrottle time.Duration
}

// AuthServiceConfig menampung seluruh dependensi AuthService.
type AuthServiceConfig struct {
	Users       repository.UserRepository
	Tokens      repository.TokenStore
	ResetTokens repository.PasswordResetRepository
	JWT         *jwt.Manager
	Policy      PasswordPolicy
}

type authService struct {
	users       repository.UserRepository
	tokens      repository.TokenStore
	resetTokens repository.PasswordResetRepository
	jwt         *jwt.Manager
	policy      PasswordPolicy
}

// NewAuthService membuat AuthService.
func NewAuthService(cfg AuthServiceConfig) AuthService {
	return &authService{
		users:       cfg.Users,
		tokens:      cfg.Tokens,
		resetTokens: cfg.ResetTokens,
		jwt:         cfg.JWT,
		policy:      cfg.Policy,
	}
}

// Login memvalidasi kredensial lalu menerbitkan access + refresh token.
//
// Password diverifikasi dengan bcrypt sehingga kompatibel dengan hash Laravel
// (baik prefix `$2y$` maupun `$2a$`).
func (s *authService) Login(ctx context.Context, req dto.LoginRequest) (*dto.AuthResponse, error) {
	username := strings.TrimSpace(req.Username)

	user, err := s.users.FindByUsername(ctx, username)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			// Jangan bocorkan apakah username terdaftar atau tidak.
			return nil, apperror.Unauthenticated(errInvalidCredentials)
		}
		return nil, apperror.Internal(err)
	}

	if !hash.Compare(user.Password, req.Password) {
		return nil, apperror.Unauthenticated(errInvalidCredentials)
	}

	if !user.IsActive {
		return nil, apperror.Forbidden(errAccountInactive).WithCode(apperror.CodeAccountInactive)
	}

	roles, err := s.users.RoleNames(ctx, user.ID)
	if err != nil {
		return nil, apperror.Internal(err)
	}

	access, refresh, expiresIn, err := s.issueTokens(user.ID, roles)
	if err != nil {
		return nil, apperror.Internal(err)
	}

	now := time.Now()
	if err := s.users.UpdateLastLogin(ctx, user.ID, now); err != nil {
		slog.Warn("gagal memperbarui last_login_at", "user_id", user.ID, "error", err)
	} else {
		user.LastLoginAt = &now
	}

	return &dto.AuthResponse{
		AccessToken:  access,
		RefreshToken: refresh,
		TokenType:    tokenTypeBearer,
		ExpiresIn:    expiresIn,
		User:         dto.NewUserResponse(user, roles),
	}, nil
}

// Refresh memverifikasi refresh token, memutar (rotate) token, lalu menerbitkan
// pasangan access + refresh token baru. Refresh token lama langsung di-revoke
// sehingga tidak dapat dipakai ulang (mendeteksi reuse).
func (s *authService) Refresh(ctx context.Context, refreshToken string) (*dto.RefreshResponse, error) {
	refreshToken = strings.TrimSpace(refreshToken)
	if refreshToken == "" {
		return nil, apperror.Unauthenticated(errInvalidRefreshToken)
	}

	claims, err := s.jwt.ParseExpected(refreshToken, jwt.TypeRefresh)
	if err != nil {
		return nil, apperror.Unauthenticated(errInvalidRefreshToken)
	}

	userID, err := claims.UserID()
	if err != nil {
		return nil, apperror.Unauthenticated(errInvalidRefreshToken)
	}

	if claims.ID == "" || s.tokens.IsRevoked(claims.ID) {
		return nil, apperror.Unauthenticated(errInvalidRefreshToken)
	}

	user, err := s.users.FindByID(ctx, userID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, apperror.Unauthenticated(errInvalidRefreshToken)
		}
		return nil, apperror.Internal(err)
	}
	if !user.IsActive {
		return nil, apperror.Forbidden(errAccountInactive).WithCode(apperror.CodeAccountInactive)
	}

	roles, err := s.users.RoleNames(ctx, userID)
	if err != nil {
		return nil, apperror.Internal(err)
	}

	access, newRefresh, expiresIn, err := s.issueTokens(userID, roles)
	if err != nil {
		return nil, apperror.Internal(err)
	}

	// Rotasi: token lama tidak berlaku lagi.
	s.tokens.Revoke(claims.ID, s.expiryOf(claims))

	return &dto.RefreshResponse{
		AccessToken:  access,
		RefreshToken: newRefresh,
		TokenType:    tokenTypeBearer,
		ExpiresIn:    expiresIn,
	}, nil
}

// Me mengambil profil user yang sedang login beserta peran & relasinya.
func (s *authService) Me(ctx context.Context, userID uint64) (*dto.UserResponse, error) {
	user, err := s.users.FindByID(ctx, userID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, apperror.NotFound(errUserNotFound)
		}
		return nil, apperror.Internal(err)
	}

	roles, err := s.users.RoleNames(ctx, userID)
	if err != nil {
		return nil, apperror.Internal(err)
	}

	return dto.NewUserResponse(user, roles), nil
}

// Logout mencabut refresh token yang diberikan. Bersifat idempoten: token yang
// tidak valid/kosong tetap dianggap logout berhasil (access token stateless
// berumur pendek dan akan kadaluarsa dengan sendirinya).
func (s *authService) Logout(_ context.Context, userID uint64, refreshToken string) error {
	refreshToken = strings.TrimSpace(refreshToken)
	if refreshToken == "" {
		return nil
	}

	claims, err := s.jwt.Parse(refreshToken)
	if err != nil || claims.Type != jwt.TypeRefresh || claims.ID == "" {
		return nil
	}

	// Hanya boleh mencabut token milik user yang terautentikasi.
	if subject, err := claims.UserID(); err != nil || subject != userID {
		return nil
	}

	s.tokens.Revoke(claims.ID, s.expiryOf(claims))
	return nil
}

// issueTokens menerbitkan pasangan access + refresh token.
func (s *authService) issueTokens(userID uint64, roles []string) (access string, refresh string, expiresIn int64, err error) {
	access, accessExp, err := s.jwt.GenerateAccess(userID, roles)
	if err != nil {
		return "", "", 0, err
	}
	refresh, _, _, err = s.jwt.GenerateRefresh(userID)
	if err != nil {
		return "", "", 0, err
	}
	return access, refresh, secondsUntil(accessExp), nil
}

// expiryOf mengambil waktu kadaluarsa claims, atau memperkirakan dari TTL refresh.
func (s *authService) expiryOf(claims *jwt.Claims) time.Time {
	if claims != nil && claims.ExpiresAt != nil {
		return claims.ExpiresAt.Time
	}
	return time.Now().Add(s.jwt.RefreshTTL())
}

// secondsUntil menghitung sisa detik hingga waktu tertentu (minimal 0).
func secondsUntil(t time.Time) int64 {
	remaining := time.Until(t)
	if remaining <= 0 {
		return 0
	}
	return int64(remaining.Seconds())
}

// ChangePassword mengganti password user yang sedang login (PUT /auth/password).
//
// Meniru PasswordController@update Laravel: verifikasi `current_password` lalu
// simpan hash password baru. Bila current_password salah dikembalikan 422 pada
// key `current_password` (setara rule `current_password`).
func (s *authService) ChangePassword(ctx context.Context, userID uint64, req dto.ChangePasswordRequest) error {
	user, err := s.users.FindByID(ctx, userID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return apperror.NotFound(errUserNotFound)
		}
		return apperror.Internal(err)
	}

	if !hash.Compare(user.Password, req.CurrentPassword) {
		return apperror.Validation(map[string][]string{
			"current_password": {errCurrentPasswordWrong},
		})
	}

	if err := s.enforcePasswordPolicy(req.Password); err != nil {
		return err
	}

	hashed, err := hash.Hash(req.Password)
	if err != nil {
		return apperror.Internal(err)
	}

	if err := s.users.UpdatePassword(ctx, userID, hashed); err != nil {
		return apperror.Internal(err)
	}

	return nil
}

// ForgotPassword membuat token reset password untuk email terdaftar.
//
// Meniru PasswordResetLinkController@store + DatabaseTokenRepository Laravel:
// token acak dibuat, di-hash (bcrypt) sebelum disimpan, hanya satu token aktif
// per email, dan permintaan berikutnya dalam 60 detik ditolak (throttle).
func (s *authService) ForgotPassword(ctx context.Context, req dto.ForgotPasswordRequest) error {
	email := strings.ToLower(strings.TrimSpace(req.Email))

	user, err := s.users.FindByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			// Anti-enumerasi: balas seolah-olah berhasil.
			slog.Info("permintaan reset password untuk email tak terdaftar", "email", email)
			return nil
		}
		return apperror.Internal(err)
	}

	now := time.Now()

	existing, err := s.resetTokens.FindByEmail(ctx, email)
	switch {
	case err == nil:
		// Throttle: token yang baru dibuat belum boleh diganti.
		if existing.CreatedAt != nil && now.Sub(*existing.CreatedAt) < s.policy.ResetThrottle {
			return apperror.New(429, apperror.CodeTooManyRequests, errResetThrottled)
		}
	case errors.Is(err, repository.ErrNotFound):
		// belum ada token aktif -> lanjut
	default:
		return apperror.Internal(err)
	}

	token, err := generateToken(60)
	if err != nil {
		return apperror.Internal(err)
	}

	hashedToken, err := hash.Hash(token)
	if err != nil {
		return apperror.Internal(err)
	}

	if err := s.resetTokens.Upsert(ctx, email, hashedToken, now); err != nil {
		return apperror.Internal(err)
	}

	// Token plain-text tidak dikembalikan lewat API (hanya untuk tautan email).
	// Pada LOG_LEVEL=debug nilainya dicatat agar pengujian lokal lebih mudah.
	slog.Debug("token reset password dibuat", "email", email, "user_id", user.ID, "token", token)

	return nil
}

// ResetPassword menetapkan password baru memakai token reset yang valid.
//
// Meniru PasswordBroker::reset Laravel: verifikasi token (bcrypt) + masa berlaku
// (passwords.users.expire, default 60 menit), simpan password baru, lalu hapus
// token (sekali pakai). `remember_token` diisi string acak seperti Laravel.
func (s *authService) ResetPassword(ctx context.Context, req dto.ResetPasswordRequest) error {
	email := strings.ToLower(strings.TrimSpace(req.Email))

	invalidToken := func() error {
		return apperror.Validation(map[string][]string{"email": {errInvalidResetToken}})
	}

	record, err := s.resetTokens.FindByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return invalidToken()
		}
		return apperror.Internal(err)
	}

	if !hash.Compare(record.Token, req.Token) {
		return invalidToken()
	}
	if record.CreatedAt == nil || time.Since(*record.CreatedAt) > s.policy.ResetExpire {
		return invalidToken()
	}

	user, err := s.users.FindByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return invalidToken()
		}
		return apperror.Internal(err)
	}

	if err := s.enforcePasswordPolicy(req.Password); err != nil {
		return err
	}

	hashed, err := hash.Hash(req.Password)
	if err != nil {
		return apperror.Internal(err)
	}

	rememberToken, err := generateToken(60)
	if err != nil {
		return apperror.Internal(err)
	}

	if err := s.users.ResetPassword(ctx, user.ID, hashed, rememberToken); err != nil {
		return apperror.Internal(err)
	}

	// Token bersifat sekali pakai.
	if err := s.resetTokens.Delete(ctx, email); err != nil {
		slog.Warn("gagal menghapus token reset setelah reset berhasil", "email", email, "error", err)
	}

	return nil
}

// enforcePasswordPolicy menegakkan minimum panjang password dari konfigurasi.
// Batas dasar (8 karakter / Password::defaults()) sudah dijaga oleh DTO; fungsi
// ini hanya berlaku bila konfigurasi menaikkan nilai minimum.
func (s *authService) enforcePasswordPolicy(password string) error {
	if s.policy.MinLength <= 8 {
		return nil
	}
	if utf8.RuneCountInString(password) < s.policy.MinLength {
		return apperror.Validation(map[string][]string{
			"password": {fmt.Sprintf("password minimal %d karakter.", s.policy.MinLength)},
		})
	}
	return nil
}

// generateToken menghasilkan token acak hex sepanjang n karakter.
func generateToken(n int) (string, error) {
	if n < 1 {
		n = 60
	}
	buf := make([]byte, (n+1)/2)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf)[:n], nil
}
