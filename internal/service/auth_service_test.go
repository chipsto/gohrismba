package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"mbahris-api/internal/dto"
	"mbahris-api/internal/models"
	"mbahris-api/internal/repository"
	"mbahris-api/pkg/apperror"
	"mbahris-api/pkg/hash"
	"mbahris-api/pkg/jwt"
)

const (
	testSecret = "unit-test-secret-please-change"

	// bcrypt("password") yang dibuat PHP password_hash() -> prefix `$2y$`.
	laravelBcryptHashOfPassword = "$2y$10$92IXUNpkjO0rOQ5byMi.Ye4oKoEa3Ro9llC/.og/at2.uheWG/igi"
)

// fakeUserRepo adalah implementasi in-memory dari repository.UserRepository.
type fakeUserRepo struct {
	users           map[uint64]*models.User
	roles           map[uint64][]string
	lastLogin       map[uint64]time.Time
	passwordUpdates []uint64
}

func newFakeUserRepo() *fakeUserRepo {
	return &fakeUserRepo{
		users:     map[uint64]*models.User{},
		roles:     map[uint64][]string{},
		lastLogin: map[uint64]time.Time{},
	}
}

func (f *fakeUserRepo) seed(id uint64, username, passwordHash string, active bool, roles ...string) *models.User {
	email := username
	user := &models.User{
		ID:       id,
		Name:     "Test User",
		Username: &username,
		Email:    &email,
		Password: passwordHash,
		IsActive: active,
	}
	f.users[id] = user
	f.roles[id] = roles
	return user
}

func (f *fakeUserRepo) FindByUsername(_ context.Context, username string) (*models.User, error) {
	for _, user := range f.users {
		if user.Username != nil && strings.EqualFold(*user.Username, username) {
			clone := *user
			return &clone, nil
		}
	}
	return nil, repository.ErrNotFound
}

func (f *fakeUserRepo) FindByEmail(_ context.Context, email string) (*models.User, error) {
	for _, user := range f.users {
		if user.Email != nil && strings.EqualFold(*user.Email, email) {
			clone := *user
			return &clone, nil
		}
	}
	return nil, repository.ErrNotFound
}

func (f *fakeUserRepo) FindByID(_ context.Context, id uint64) (*models.User, error) {
	user, ok := f.users[id]
	if !ok {
		return nil, repository.ErrNotFound
	}
	clone := *user
	return &clone, nil
}

func (f *fakeUserRepo) UpdateLastLogin(_ context.Context, id uint64, at time.Time) error {
	f.lastLogin[id] = at
	return nil
}

func (f *fakeUserRepo) RoleNames(_ context.Context, userID uint64) ([]string, error) {
	return f.roles[userID], nil
}

func (f *fakeUserRepo) UpdatePassword(_ context.Context, id uint64, hashedPassword string) error {
	user, ok := f.users[id]
	if !ok {
		return repository.ErrNotFound
	}
	user.Password = hashedPassword
	f.passwordUpdates = append(f.passwordUpdates, id)
	return nil
}

func (f *fakeUserRepo) ResetPassword(_ context.Context, id uint64, hashedPassword, rememberToken string) error {
	user, ok := f.users[id]
	if !ok {
		return repository.ErrNotFound
	}
	user.Password = hashedPassword
	user.RememberToken = &rememberToken
	f.passwordUpdates = append(f.passwordUpdates, id)
	return nil
}

// fakePasswordResetRepo adalah implementasi in-memory dari
// repository.PasswordResetRepository.
type fakePasswordResetRepo struct {
	records map[string]models.PasswordResetToken
}

func newFakePasswordResetRepo() *fakePasswordResetRepo {
	return &fakePasswordResetRepo{records: map[string]models.PasswordResetToken{}}
}

func (f *fakePasswordResetRepo) FindByEmail(_ context.Context, email string) (*models.PasswordResetToken, error) {
	record, ok := f.records[email]
	if !ok {
		return nil, repository.ErrNotFound
	}
	clone := record
	return &clone, nil
}

func (f *fakePasswordResetRepo) Upsert(_ context.Context, email, hashedToken string, createdAt time.Time) error {
	f.records[email] = models.PasswordResetToken{Email: email, Token: hashedToken, CreatedAt: &createdAt}
	return nil
}

func (f *fakePasswordResetRepo) Delete(_ context.Context, email string) error {
	delete(f.records, email)
	return nil
}

// seed menyimpan token reset (plain-text akan di-hash seperti Laravel).
func (f *fakePasswordResetRepo) seed(email, plainToken string, createdAt time.Time) error {
	hashed, err := hash.Hash(plainToken)
	if err != nil {
		return err
	}
	f.records[email] = models.PasswordResetToken{Email: email, Token: hashed, CreatedAt: &createdAt}
	return nil
}

// defaultPolicy meniru config/auth.php Laravel: min 8, expire 60 menit,
// throttle 60 detik.
func defaultPolicy() PasswordPolicy {
	return PasswordPolicy{
		MinLength:     8,
		ResetExpire:   60 * time.Minute,
		ResetThrottle: 60 * time.Second,
	}
}

func newTestService(repo repository.UserRepository, store repository.TokenStore) (AuthService, *jwt.Manager) {
	svc, manager, _ := newTestServiceWithReset(repo, store)
	return svc, manager
}

func newTestServiceWithReset(repo repository.UserRepository, store repository.TokenStore) (AuthService, *jwt.Manager, *fakePasswordResetRepo) {
	resetRepo := newFakePasswordResetRepo()
	manager := jwt.NewManager(testSecret, "mbahris-api-test", 15*time.Minute, 24*time.Hour)

	svc := NewAuthService(AuthServiceConfig{
		Users:       repo,
		Tokens:      store,
		ResetTokens: resetRepo,
		JWT:         manager,
		Policy:      defaultPolicy(),
	})

	return svc, manager, resetRepo
}

func assertAppError(t *testing.T, err error, status int, code string) {
	t.Helper()
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	var appErr *apperror.Error
	if !errors.As(err, &appErr) {
		t.Fatalf("expected *apperror.Error, got %T (%v)", err, err)
	}
	if appErr.Status != status {
		t.Fatalf("status = %d, want %d (err: %v)", appErr.Status, status, err)
	}
	if appErr.Code != code {
		t.Fatalf("code = %q, want %q (err: %v)", appErr.Code, code, err)
	}
}

func TestLoginSuccessWithLaravelBcryptHash(t *testing.T) {
	repo := newFakeUserRepo()
	repo.seed(1, "budi@example.com", laravelBcryptHashOfPassword, true, models.RoleStaff, models.RoleManager)
	svc, manager := newTestService(repo, repository.NewMemoryTokenStore())

	res, err := svc.Login(context.Background(), dto.LoginRequest{
		Username: "BUDI@example.com", // username harus case-insensitive
		Password: "password",
	})
	if err != nil {
		t.Fatalf("Login() error tak terduga: %v", err)
	}
	if res.AccessToken == "" || res.RefreshToken == "" {
		t.Fatal("access/refresh token harus terisi")
	}
	if res.TokenType != "Bearer" {
		t.Fatalf("token_type = %q, want Bearer", res.TokenType)
	}
	if res.ExpiresIn <= 0 {
		t.Fatalf("expires_in = %d, want > 0", res.ExpiresIn)
	}
	if res.User == nil || res.User.Username == nil || *res.User.Username != "budi@example.com" {
		t.Fatalf("data user pada response tidak sesuai: %+v", res.User)
	}
	if len(res.User.Roles) != 2 {
		t.Fatalf("roles = %v, want 2 item", res.User.Roles)
	}

	claims, err := manager.ParseExpected(res.AccessToken, jwt.TypeAccess)
	if err != nil {
		t.Fatalf("access token harus valid: %v", err)
	}
	if uid, _ := claims.UserID(); uid != 1 {
		t.Fatalf("sub = %d, want 1", uid)
	}

	if _, ok := repo.lastLogin[1]; !ok {
		t.Fatal("last_login_at harus diperbarui saat login sukses")
	}
	if res.User.LastLoginAt == nil {
		t.Fatal("last_login_at harus ada pada response user")
	}
}

func TestLoginSuccessWithGoBcryptHash(t *testing.T) {
	hashed, err := hash.Hash("rahasia123")
	if err != nil {
		t.Fatalf("hash.Hash() error: %v", err)
	}

	repo := newFakeUserRepo()
	repo.seed(2, "siti@example.com", hashed, true, models.RoleAdmin)
	svc, _ := newTestService(repo, repository.NewMemoryTokenStore())

	if _, err := svc.Login(context.Background(), dto.LoginRequest{
		Username: "siti@example.com",
		Password: "rahasia123",
	}); err != nil {
		t.Fatalf("Login() dengan hash bcrypt Go harus berhasil: %v", err)
	}
}

func TestLoginInvalidCredentials(t *testing.T) {
	repo := newFakeUserRepo()
	repo.seed(1, "budi@example.com", laravelBcryptHashOfPassword, true, models.RoleStaff)
	svc, _ := newTestService(repo, repository.NewMemoryTokenStore())

	cases := map[string]dto.LoginRequest{
		"password salah":       {Username: "budi@example.com", Password: "salah-sekali"},
		"username tak dikenal": {Username: "hantu@example.com", Password: "password"},
	}
	for name, req := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := svc.Login(context.Background(), req)
			assertAppError(t, err, 401, apperror.CodeUnauthenticated)
		})
	}
}

func TestLoginInactiveAccount(t *testing.T) {
	repo := newFakeUserRepo()
	repo.seed(3, "nonaktif@example.com", laravelBcryptHashOfPassword, false, models.RoleStaff)
	svc, _ := newTestService(repo, repository.NewMemoryTokenStore())

	_, err := svc.Login(context.Background(), dto.LoginRequest{
		Username: "nonaktif@example.com",
		Password: "password",
	})
	assertAppError(t, err, 403, apperror.CodeAccountInactive)
}

func TestRefreshRotatesAndRevokesOldToken(t *testing.T) {
	repo := newFakeUserRepo()
	repo.seed(1, "budi@example.com", laravelBcryptHashOfPassword, true, models.RoleStaff)
	svc, _ := newTestService(repo, repository.NewMemoryTokenStore())

	login, err := svc.Login(context.Background(), dto.LoginRequest{Username: "budi@example.com", Password: "password"})
	if err != nil {
		t.Fatalf("Login() error: %v", err)
	}
	oldRefresh := login.RefreshToken

	refreshed, err := svc.Refresh(context.Background(), oldRefresh)
	if err != nil {
		t.Fatalf("Refresh() error: %v", err)
	}
	if refreshed.AccessToken == "" || refreshed.RefreshToken == "" {
		t.Fatal("token hasil refresh harus terisi")
	}
	if refreshed.RefreshToken == oldRefresh {
		t.Fatal("refresh token harus dirotasi (berbeda dari sebelumnya)")
	}

	// Token lama sudah dicabut -> tidak boleh dipakai lagi.
	_, err = svc.Refresh(context.Background(), oldRefresh)
	assertAppError(t, err, 401, apperror.CodeUnauthenticated)

	// Token baru masih berlaku.
	if _, err := svc.Refresh(context.Background(), refreshed.RefreshToken); err != nil {
		t.Fatalf("refresh token baru harus valid: %v", err)
	}
}

func TestRefreshRejectsAccessToken(t *testing.T) {
	repo := newFakeUserRepo()
	repo.seed(1, "budi@example.com", laravelBcryptHashOfPassword, true, models.RoleStaff)
	svc, _ := newTestService(repo, repository.NewMemoryTokenStore())

	login, err := svc.Login(context.Background(), dto.LoginRequest{Username: "budi@example.com", Password: "password"})
	if err != nil {
		t.Fatalf("Login() error: %v", err)
	}

	_, err = svc.Refresh(context.Background(), login.AccessToken) // tipe token salah
	assertAppError(t, err, 401, apperror.CodeUnauthenticated)
}

func TestMeReturnsUserWithRoles(t *testing.T) {
	repo := newFakeUserRepo()
	repo.seed(1, "budi@example.com", laravelBcryptHashOfPassword, true, models.RoleGeneralManager)
	svc, _ := newTestService(repo, repository.NewMemoryTokenStore())

	user, err := svc.Me(context.Background(), 1)
	if err != nil {
		t.Fatalf("Me() error: %v", err)
	}
	if user.Username == nil || *user.Username != "budi@example.com" || len(user.Roles) != 1 {
		t.Fatalf("data user tidak sesuai: %+v", user)
	}
	if user.Permissions == nil {
		t.Fatal("permissions harus berupa array (bukan null) demi kontrak Android")
	}

	_, err = svc.Me(context.Background(), 999)
	assertAppError(t, err, 404, apperror.CodeNotFound)
}

func TestLogoutRevokesRefreshToken(t *testing.T) {
	repo := newFakeUserRepo()
	repo.seed(1, "budi@example.com", laravelBcryptHashOfPassword, true, models.RoleStaff)
	svc, _ := newTestService(repo, repository.NewMemoryTokenStore())

	login, err := svc.Login(context.Background(), dto.LoginRequest{Username: "budi@example.com", Password: "password"})
	if err != nil {
		t.Fatalf("Login() error: %v", err)
	}

	if err := svc.Logout(context.Background(), 1, login.RefreshToken); err != nil {
		t.Fatalf("Logout() error: %v", err)
	}

	_, err = svc.Refresh(context.Background(), login.RefreshToken)
	assertAppError(t, err, 401, apperror.CodeUnauthenticated)
}

func TestLogoutIsIdempotent(t *testing.T) {
	repo := newFakeUserRepo()
	repo.seed(1, "budi@example.com", laravelBcryptHashOfPassword, true, models.RoleStaff)
	svc, _ := newTestService(repo, repository.NewMemoryTokenStore())

	if err := svc.Logout(context.Background(), 1, ""); err != nil {
		t.Fatalf("Logout() tanpa token harus sukses: %v", err)
	}
	if err := svc.Logout(context.Background(), 1, "token.asal.asalan"); err != nil {
		t.Fatalf("Logout() dengan token invalid harus tetap sukses: %v", err)
	}
}

func TestLogoutCannotRevokeOtherUsersToken(t *testing.T) {
	repo := newFakeUserRepo()
	repo.seed(1, "budi@example.com", laravelBcryptHashOfPassword, true, models.RoleStaff)
	repo.seed(2, "siti@example.com", laravelBcryptHashOfPassword, true, models.RoleStaff)
	svc, _ := newTestService(repo, repository.NewMemoryTokenStore())

	login, err := svc.Login(context.Background(), dto.LoginRequest{Username: "budi@example.com", Password: "password"})
	if err != nil {
		t.Fatalf("Login() error: %v", err)
	}

	// User 2 mencoba mencabut refresh token milik user 1.
	if err := svc.Logout(context.Background(), 2, login.RefreshToken); err != nil {
		t.Fatalf("Logout() error: %v", err)
	}

	// Token user 1 harus tetap valid.
	if _, err := svc.Refresh(context.Background(), login.RefreshToken); err != nil {
		t.Fatalf("token milik user lain tidak boleh tercabut: %v", err)
	}
}

// assertValidationError memastikan error bertipe 422 VALIDATION_ERROR dengan
// FieldErrors yang memuat key tertentu.
func assertValidationError(t *testing.T, err error, field string) {
	t.Helper()
	var appErr *apperror.Error
	if !errors.As(err, &appErr) {
		t.Fatalf("expected *apperror.Error, got %T (%v)", err, err)
	}
	if appErr.Status != 422 || appErr.Code != apperror.CodeValidationError {
		t.Fatalf("status/code = %d/%s, want 422/%s", appErr.Status, appErr.Code, apperror.CodeValidationError)
	}
	if _, ok := appErr.FieldErrors[field]; !ok {
		t.Fatalf("FieldErrors harus memuat key %q, got %v", field, appErr.FieldErrors)
	}
}

// -----------------------------------------------------------------------------
// PUT /auth/password
// -----------------------------------------------------------------------------

func TestChangePasswordSuccess(t *testing.T) {
	repo := newFakeUserRepo()
	repo.seed(1, "budi@example.com", laravelBcryptHashOfPassword, true, models.RoleStaff) // password: "password"
	svc, _ := newTestService(repo, repository.NewMemoryTokenStore())

	err := svc.ChangePassword(context.Background(), 1, dto.ChangePasswordRequest{
		CurrentPassword:      "password",
		Password:             "PasswordBaru123",
		PasswordConfirmation: "PasswordBaru123",
	})
	if err != nil {
		t.Fatalf("ChangePassword() error: %v", err)
	}

	if hash.Compare(repo.users[1].Password, "password") {
		t.Fatal("password lama seharusnya tidak berlaku lagi")
	}
	if !hash.Compare(repo.users[1].Password, "PasswordBaru123") {
		t.Fatal("password baru harus tersimpan sebagai hash bcrypt")
	}
	if len(repo.passwordUpdates) != 1 {
		t.Fatalf("UpdatePassword harus dipanggil sekali, got %d", len(repo.passwordUpdates))
	}

	// Login dengan password baru harus berhasil.
	if _, err := svc.Login(context.Background(), dto.LoginRequest{
		Username: "budi@example.com", Password: "PasswordBaru123",
	}); err != nil {
		t.Fatalf("login dengan password baru harus berhasil: %v", err)
	}
}

func TestChangePasswordWrongCurrentPassword(t *testing.T) {
	repo := newFakeUserRepo()
	repo.seed(1, "budi@example.com", laravelBcryptHashOfPassword, true, models.RoleStaff)
	svc, _ := newTestService(repo, repository.NewMemoryTokenStore())

	before := repo.users[1].Password

	err := svc.ChangePassword(context.Background(), 1, dto.ChangePasswordRequest{
		CurrentPassword:      "salah-sekali",
		Password:             "PasswordBaru123",
		PasswordConfirmation: "PasswordBaru123",
	})
	assertValidationError(t, err, "current_password")

	if repo.users[1].Password != before {
		t.Fatal("password tidak boleh berubah saat current_password salah")
	}
}

func TestChangePasswordUserNotFound(t *testing.T) {
	repo := newFakeUserRepo()
	svc, _ := newTestService(repo, repository.NewMemoryTokenStore())

	err := svc.ChangePassword(context.Background(), 999, dto.ChangePasswordRequest{
		CurrentPassword:      "apa-saja",
		Password:             "PasswordBaru123",
		PasswordConfirmation: "PasswordBaru123",
	})
	assertAppError(t, err, 404, apperror.CodeNotFound)
}

// -----------------------------------------------------------------------------
// POST /auth/forgot-password
// -----------------------------------------------------------------------------

func TestForgotPasswordStoresHashedToken(t *testing.T) {
	repo := newFakeUserRepo()
	repo.seed(1, "budi@example.com", laravelBcryptHashOfPassword, true, models.RoleStaff)
	svc, _, resetRepo := newTestServiceWithReset(repo, repository.NewMemoryTokenStore())

	if err := svc.ForgotPassword(context.Background(), dto.ForgotPasswordRequest{Email: "BUDI@example.com"}); err != nil {
		t.Fatalf("ForgotPassword() error: %v", err)
	}

	record, err := resetRepo.FindByEmail(context.Background(), "budi@example.com")
	if err != nil {
		t.Fatalf("token reset harus tersimpan: %v", err)
	}
	if !strings.HasPrefix(record.Token, "$2") {
		t.Fatalf("token harus di-hash bcrypt (prefix $2), got %q", record.Token)
	}
	if record.CreatedAt == nil {
		t.Fatal("created_at harus terisi")
	}
}

func TestForgotPasswordUnknownEmailIsSilent(t *testing.T) {
	repo := newFakeUserRepo()
	repo.seed(1, "budi@example.com", laravelBcryptHashOfPassword, true, models.RoleStaff)
	svc, _, resetRepo := newTestServiceWithReset(repo, repository.NewMemoryTokenStore())

	if err := svc.ForgotPassword(context.Background(), dto.ForgotPasswordRequest{Email: "hantu@example.com"}); err != nil {
		t.Fatalf("email tak terdaftar tidak boleh mengembalikan error: %v", err)
	}
	if _, err := resetRepo.FindByEmail(context.Background(), "hantu@example.com"); err == nil {
		t.Fatal("tidak boleh ada token untuk email tak terdaftar")
	}
}

func TestForgotPasswordThrottled(t *testing.T) {
	repo := newFakeUserRepo()
	repo.seed(1, "budi@example.com", laravelBcryptHashOfPassword, true, models.RoleStaff)
	svc, _, resetRepo := newTestServiceWithReset(repo, repository.NewMemoryTokenStore())

	if err := resetRepo.seed("budi@example.com", "token-lama", time.Now()); err != nil {
		t.Fatalf("seed error: %v", err)
	}

	err := svc.ForgotPassword(context.Background(), dto.ForgotPasswordRequest{Email: "budi@example.com"})
	assertAppError(t, err, 429, apperror.CodeTooManyRequests)
}

// -----------------------------------------------------------------------------
// POST /auth/reset-password
// -----------------------------------------------------------------------------

func TestResetPasswordWithValidToken(t *testing.T) {
	repo := newFakeUserRepo()
	repo.seed(1, "budi@example.com", laravelBcryptHashOfPassword, true, models.RoleStaff)
	svc, _, resetRepo := newTestServiceWithReset(repo, repository.NewMemoryTokenStore())

	if err := resetRepo.seed("budi@example.com", "token-rahasia-60", time.Now()); err != nil {
		t.Fatalf("seed error: %v", err)
	}

	err := svc.ResetPassword(context.Background(), dto.ResetPasswordRequest{
		Email:                "budi@example.com",
		Token:                "token-rahasia-60",
		Password:             "PasswordBaru123",
		PasswordConfirmation: "PasswordBaru123",
	})
	if err != nil {
		t.Fatalf("ResetPassword() error: %v", err)
	}

	if !hash.Compare(repo.users[1].Password, "PasswordBaru123") {
		t.Fatal("password baru harus tersimpan")
	}
	if repo.users[1].RememberToken == nil || *repo.users[1].RememberToken == "" {
		t.Fatal("remember_token harus diisi (seperti NewPasswordController Laravel)")
	}

	// Token bersifat sekali pakai.
	if _, err := resetRepo.FindByEmail(context.Background(), "budi@example.com"); err == nil {
		t.Fatal("token reset harus terhapus setelah dipakai")
	}

	// Password lama tidak berlaku lagi, password baru bisa dipakai login.
	if _, err := svc.Login(context.Background(), dto.LoginRequest{
		Username: "budi@example.com", Password: "password",
	}); err == nil {
		t.Fatal("password lama seharusnya sudah tidak berlaku")
	}
	if _, err := svc.Login(context.Background(), dto.LoginRequest{
		Username: "budi@example.com", Password: "PasswordBaru123",
	}); err != nil {
		t.Fatalf("login dengan password baru harus berhasil: %v", err)
	}
}

func TestResetPasswordInvalidToken(t *testing.T) {
	repo := newFakeUserRepo()
	repo.seed(1, "budi@example.com", laravelBcryptHashOfPassword, true, models.RoleStaff)
	svc, _, resetRepo := newTestServiceWithReset(repo, repository.NewMemoryTokenStore())

	if err := resetRepo.seed("budi@example.com", "token-benar", time.Now()); err != nil {
		t.Fatalf("seed error: %v", err)
	}

	err := svc.ResetPassword(context.Background(), dto.ResetPasswordRequest{
		Email:                "budi@example.com",
		Token:                "token-salah",
		Password:             "PasswordBaru123",
		PasswordConfirmation: "PasswordBaru123",
	})
	assertValidationError(t, err, "email")

	if !hash.Compare(repo.users[1].Password, "password") {
		t.Fatal("password tidak boleh berubah saat token salah")
	}
}

func TestResetPasswordExpiredToken(t *testing.T) {
	repo := newFakeUserRepo()
	repo.seed(1, "budi@example.com", laravelBcryptHashOfPassword, true, models.RoleStaff)
	svc, _, resetRepo := newTestServiceWithReset(repo, repository.NewMemoryTokenStore())

	// Dibuat 61 menit lalu (> passwords.users.expire = 60 menit).
	if err := resetRepo.seed("budi@example.com", "token-kadaluarsa", time.Now().Add(-61*time.Minute)); err != nil {
		t.Fatalf("seed error: %v", err)
	}

	err := svc.ResetPassword(context.Background(), dto.ResetPasswordRequest{
		Email:                "budi@example.com",
		Token:                "token-kadaluarsa",
		Password:             "PasswordBaru123",
		PasswordConfirmation: "PasswordBaru123",
	})
	assertValidationError(t, err, "email")
}

func TestResetPasswordWithoutTokenRecord(t *testing.T) {
	repo := newFakeUserRepo()
	repo.seed(1, "budi@example.com", laravelBcryptHashOfPassword, true, models.RoleStaff)
	svc, _ := newTestService(repo, repository.NewMemoryTokenStore())

	err := svc.ResetPassword(context.Background(), dto.ResetPasswordRequest{
		Email:                "budi@example.com",
		Token:                "token-apa-saja",
		Password:             "PasswordBaru123",
		PasswordConfirmation: "PasswordBaru123",
	})
	assertValidationError(t, err, "email")
}
