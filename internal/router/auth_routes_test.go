// Package router_test berisi pengujian endpoint-level: memakai engine Gin asli
// (router + middleware Auth) dengan AuthService palsu, sehingga setiap endpoint
// dapat diperiksa HTTP status dan struktur JSON-nya tanpa menyentuh database.
package router_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"mbahris-api/internal/config"
	"mbahris-api/internal/dto"
	"mbahris-api/internal/handler"
	"mbahris-api/internal/router"
	"mbahris-api/internal/service"
	"mbahris-api/pkg/apperror"
	"mbahris-api/pkg/jwt"
)

const (
	testJWTSecret = "router-test-secret"
	testUserID    = uint64(42)
)

// fakeAuthService adalah implementasi service.AuthService untuk pengujian.
type fakeAuthService struct {
	loginErr   error
	refreshErr error
	meErr      error
	logoutErr  error
	changeErr  error
	forgotErr  error
	resetErr   error

	lastLogin    dto.LoginRequest
	lastRefresh  string
	lastLogout   string
	lastMeUserID uint64
	lastChange   dto.ChangePasswordRequest
	lastChangeID uint64
	lastForgot   dto.ForgotPasswordRequest
	lastReset    dto.ResetPasswordRequest
}

func (f *fakeAuthService) Login(_ context.Context, req dto.LoginRequest) (*dto.AuthResponse, error) {
	f.lastLogin = req
	if f.loginErr != nil {
		return nil, f.loginErr
	}
	return &dto.AuthResponse{
		AccessToken:  "access-token",
		RefreshToken: "refresh-token",
		TokenType:    "Bearer",
		ExpiresIn:    1800,
		User: &dto.UserResponse{
			ID:          testUserID,
			Name:        "Test User",
			Username:    &req.Username,
			IsActive:    true,
			Roles:       []string{"admin"},
			Permissions: []string{},
		},
	}, nil
}

func (f *fakeAuthService) Refresh(_ context.Context, refreshToken string) (*dto.RefreshResponse, error) {
	f.lastRefresh = refreshToken
	if f.refreshErr != nil {
		return nil, f.refreshErr
	}
	return &dto.RefreshResponse{
		AccessToken:  "new-access-token",
		RefreshToken: "new-refresh-token",
		TokenType:    "Bearer",
		ExpiresIn:    1800,
	}, nil
}

func (f *fakeAuthService) Me(_ context.Context, userID uint64) (*dto.UserResponse, error) {
	f.lastMeUserID = userID
	if f.meErr != nil {
		return nil, f.meErr
	}
	username := "test.user"
	email := "user@example.com"
	return &dto.UserResponse{
		ID:          userID,
		Name:        "Test User",
		Username:    &username,
		Email:       &email,
		IsActive:    true,
		Roles:       []string{"staff"},
		Permissions: []string{},
	}, nil
}

func (f *fakeAuthService) Logout(_ context.Context, _ uint64, refreshToken string) error {
	f.lastLogout = refreshToken
	return f.logoutErr
}

func (f *fakeAuthService) ChangePassword(_ context.Context, userID uint64, req dto.ChangePasswordRequest) error {
	f.lastChangeID = userID
	f.lastChange = req
	return f.changeErr
}

func (f *fakeAuthService) ForgotPassword(_ context.Context, req dto.ForgotPasswordRequest) error {
	f.lastForgot = req
	return f.forgotErr
}

func (f *fakeAuthService) ResetPassword(_ context.Context, req dto.ResetPasswordRequest) error {
	f.lastReset = req
	return f.resetErr
}

var _ service.AuthService = (*fakeAuthService)(nil)

// envelope adalah bentuk umum response API untuk keperluan assertion.
type envelope struct {
	Status    string              `json:"status"`
	Message   string              `json:"message"`
	Data      map[string]any      `json:"data"`
	Errors    map[string][]string `json:"errors"`
	ErrorCode string              `json:"error_code"`
}

func newTestEngine(t *testing.T, fake *fakeAuthService) (*gin.Engine, *jwt.Manager) {
	t.Helper()

	cfg := &config.Config{
		App:    config.AppConfig{Name: "MBA HRIS API (test)", Env: "test", Debug: false, Version: "test"},
		Server: config.ServerConfig{Host: "127.0.0.1", Port: "0"},
		CORS:   config.CORSConfig{AllowedOrigins: []string{"*"}},
		JWT: config.JWTConfig{
			Secret:     testJWTSecret,
			Issuer:     "mbahris-api-test",
			AccessTTL:  15 * time.Minute,
			RefreshTTL: time.Hour,
		},
	}

	manager := jwt.NewManager(cfg.JWT.Secret, cfg.JWT.Issuer, cfg.JWT.AccessTTL, cfg.JWT.RefreshTTL)

	engine := router.New(router.Dependencies{
		Config: cfg,
		Health: handler.NewHealthHandler(nil, cfg), // tidak dipakai pada pengujian ini
		Auth:   handler.NewAuthHandler(fake),
		Leave:  handler.NewLeaveHandler(&fakeLeaveService{}),
		JWT:    manager,
	})

	return engine, manager
}

func accessToken(t *testing.T, manager *jwt.Manager, userID uint64, roles ...string) string {
	t.Helper()
	token, _, err := manager.GenerateAccess(userID, roles)
	if err != nil {
		t.Fatalf("GenerateAccess() error: %v", err)
	}
	return token
}

func doRequest(engine *gin.Engine, method, path, body, token string) *httptest.ResponseRecorder {
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, reader)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, req)
	return w
}

func decodeEnvelope(t *testing.T, w *httptest.ResponseRecorder) envelope {
	t.Helper()
	var env envelope
	if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
		t.Fatalf("gagal decode envelope: %v (body: %s)", err, w.Body.String())
	}
	return env
}

// -----------------------------------------------------------------------------
// Happy path: status 200 + struktur JSON sesuai kontrak API_BLUEPRINT_GO.md §5.1
// -----------------------------------------------------------------------------

func TestAuthEndpointsHappyPath(t *testing.T) {
	cases := []struct {
		name       string
		method     string
		path       string
		body       string
		withToken  bool
		wantStatus int
		assertData func(t *testing.T, data map[string]any)
	}{
		{
			name: "login", method: http.MethodPost, path: "/api/v1/auth/login",
			body: `{"username":"user@example.com","password":"password"}`, wantStatus: 200,
			assertData: func(t *testing.T, data map[string]any) {
				for _, key := range []string{"access_token", "refresh_token", "token_type", "expires_in", "user"} {
					if _, ok := data[key]; !ok {
						t.Fatalf("data harus memuat %q, got %v", key, data)
					}
				}
			},
		},
		{
			name: "refresh", method: http.MethodPost, path: "/api/v1/auth/refresh",
			body: `{"refresh_token":"refresh-token"}`, wantStatus: 200,
			assertData: func(t *testing.T, data map[string]any) {
				for _, key := range []string{"access_token", "refresh_token", "token_type", "expires_in"} {
					if _, ok := data[key]; !ok {
						t.Fatalf("data harus memuat %q, got %v", key, data)
					}
				}
			},
		},
		{
			name: "forgot-password", method: http.MethodPost, path: "/api/v1/auth/forgot-password",
			body: `{"email":"user@example.com"}`, wantStatus: 200,
		},
		{
			name: "reset-password", method: http.MethodPost, path: "/api/v1/auth/reset-password",
			body:       `{"email":"user@example.com","token":"tok","password":"PasswordBaru123","password_confirmation":"PasswordBaru123"}`,
			wantStatus: 200,
		},
		{
			name: "me", method: http.MethodGet, path: "/api/v1/auth/me", withToken: true, wantStatus: 200,
			assertData: func(t *testing.T, data map[string]any) {
				user, ok := data["user"].(map[string]any)
				if !ok {
					t.Fatalf("data.user harus object, got %v", data["user"])
				}
				if _, ok := user["roles"]; !ok {
					t.Fatal("data.user.roles harus ada")
				}
			},
		},
		{
			name: "logout", method: http.MethodPost, path: "/api/v1/auth/logout",
			body: `{"refresh_token":"refresh-token"}`, withToken: true, wantStatus: 200,
		},
		{
			name: "change-password", method: http.MethodPut, path: "/api/v1/auth/password",
			body:       `{"current_password":"password","password":"PasswordBaru123","password_confirmation":"PasswordBaru123"}`,
			withToken:  true,
			wantStatus: 200,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeAuthService{}
			engine, manager := newTestEngine(t, fake)

			token := ""
			if tc.withToken {
				token = accessToken(t, manager, testUserID, "staff")
			}

			w := doRequest(engine, tc.method, tc.path, tc.body, token)
			if w.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d (body: %s)", w.Code, tc.wantStatus, w.Body.String())
			}
			if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
				t.Fatalf("Content-Type = %q, want application/json", ct)
			}

			env := decodeEnvelope(t, w)
			if env.Status != "success" {
				t.Fatalf("envelope.status = %q, want success (body: %s)", env.Status, w.Body.String())
			}
			if env.Message == "" {
				t.Fatal("envelope.message tidak boleh kosong")
			}
			if tc.assertData != nil {
				tc.assertData(t, env.Data)
			}
		})
	}
}

func TestProtectedAuthEndpointsRequireToken(t *testing.T) {
	cases := []struct{ method, path, body string }{
		{http.MethodGet, "/api/v1/auth/me", ""},
		{http.MethodPost, "/api/v1/auth/logout", `{}`},
		{http.MethodPut, "/api/v1/auth/password", `{"current_password":"a","password":"PasswordBaru123","password_confirmation":"PasswordBaru123"}`},
	}

	for _, tc := range cases {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			engine, _ := newTestEngine(t, &fakeAuthService{})

			w := doRequest(engine, tc.method, tc.path, tc.body, "")
			if w.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want 401 (body: %s)", w.Code, w.Body.String())
			}

			env := decodeEnvelope(t, w)
			if env.Status != "error" || env.ErrorCode != "UNAUTHENTICATED" {
				t.Fatalf("envelope = %+v, want error/UNAUTHENTICATED", env)
			}
			if env.Errors != nil {
				t.Fatalf("errors harus null untuk error umum, got %v", env.Errors)
			}
		})
	}
}

// -----------------------------------------------------------------------------
// Validasi request: 422 + errors per-field
// -----------------------------------------------------------------------------

func TestAuthEndpointsValidationErrors(t *testing.T) {
	cases := []struct {
		name       string
		method     string
		path       string
		body       string
		withToken  bool
		wantFields []string
	}{
		{"login username kosong", http.MethodPost, "/api/v1/auth/login", `{"password":"x"}`, false, []string{"username"}},
		{"login password kosong", http.MethodPost, "/api/v1/auth/login", `{"username":"user"}`, false, []string{"password"}},
		{"refresh tanpa refresh_token", http.MethodPost, "/api/v1/auth/refresh", `{}`, false, []string{"refresh_token"}},
		{"forgot-password email tidak valid", http.MethodPost, "/api/v1/auth/forgot-password", `{"email":"x"}`, false, []string{"email"}},
		{"reset-password tanpa token", http.MethodPost, "/api/v1/auth/reset-password", `{"email":"a@b.com","password":"PasswordBaru123","password_confirmation":"PasswordBaru123"}`, false, []string{"token"}},
		{"reset-password password terlalu pendek", http.MethodPost, "/api/v1/auth/reset-password", `{"email":"a@b.com","token":"t","password":"pendek","password_confirmation":"pendek"}`, false, []string{"password"}},
		{"reset-password konfirmasi beda", http.MethodPost, "/api/v1/auth/reset-password", `{"email":"a@b.com","token":"t","password":"PasswordBaru123","password_confirmation":"Beda12345"}`, false, []string{"password"}},
		{"password current_password kosong", http.MethodPut, "/api/v1/auth/password", `{"password":"PasswordBaru123","password_confirmation":"PasswordBaru123"}`, true, []string{"current_password"}},
		{"password konfirmasi beda", http.MethodPut, "/api/v1/auth/password", `{"current_password":"lama","password":"PasswordBaru123","password_confirmation":"Beda12345"}`, true, []string{"password"}},
		{"password terlalu pendek", http.MethodPut, "/api/v1/auth/password", `{"current_password":"lama","password":"pendek","password_confirmation":"pendek"}`, true, []string{"password"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			engine, manager := newTestEngine(t, &fakeAuthService{})

			token := ""
			if tc.withToken {
				token = accessToken(t, manager, testUserID, "staff")
			}

			w := doRequest(engine, tc.method, tc.path, tc.body, token)
			if w.Code != http.StatusUnprocessableEntity {
				t.Fatalf("status = %d, want 422 (body: %s)", w.Code, w.Body.String())
			}

			env := decodeEnvelope(t, w)
			if env.Status != "error" {
				t.Fatalf("envelope.status = %q, want error", env.Status)
			}
			if env.ErrorCode != "VALIDATION_ERROR" {
				t.Fatalf("error_code = %q, want VALIDATION_ERROR", env.ErrorCode)
			}
			if env.Message == "" {
				t.Fatal("envelope.message tidak boleh kosong")
			}
			for _, field := range tc.wantFields {
				msgs, ok := env.Errors[field]
				if !ok || len(msgs) == 0 {
					t.Fatalf("errors harus memuat %q, got %v", field, env.Errors)
				}
			}
		})
	}
}

func TestAuthEndpointsRejectMalformedJSON(t *testing.T) {
	cases := map[string]struct {
		body      string
		wantField string
	}{
		"json rusak":      {`{"username":`, "body"},
		"tipe data salah": {`{"username":123,"password":"password"}`, "username"},
		"body kosong":     {``, "body"},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			engine, _ := newTestEngine(t, &fakeAuthService{})

			w := doRequest(engine, http.MethodPost, "/api/v1/auth/login", tc.body, "")
			if w.Code != http.StatusUnprocessableEntity {
				t.Fatalf("status = %d, want 422 (body: %s)", w.Code, w.Body.String())
			}
			env := decodeEnvelope(t, w)
			if _, ok := env.Errors[tc.wantField]; !ok {
				t.Fatalf("errors harus memuat %q, got %v", tc.wantField, env.Errors)
			}
		})
	}
}

// -----------------------------------------------------------------------------
// Pemetaan error service -> envelope (kode & status domain)
// -----------------------------------------------------------------------------

func TestAuthServiceErrorsAreMappedToEnvelope(t *testing.T) {
	cases := []struct {
		name       string
		fake       *fakeAuthService
		method     string
		path       string
		body       string
		withToken  bool
		wantStatus int
		wantCode   string
		wantErrors bool
	}{
		{
			"login kredensial salah",
			&fakeAuthService{loginErr: apperror.Unauthenticated("Nama pengguna atau password salah.")},
			http.MethodPost, "/api/v1/auth/login", `{"username":"user","password":"password"}`,
			false, 401, "UNAUTHENTICATED", false,
		},
		{
			"login akun nonaktif",
			&fakeAuthService{loginErr: apperror.Forbidden("Akun Anda tidak aktif.").WithCode(apperror.CodeAccountInactive)},
			http.MethodPost, "/api/v1/auth/login", `{"username":"user","password":"password"}`,
			false, 403, "ACCOUNT_INACTIVE", false,
		},
		{
			"refresh token invalid",
			&fakeAuthService{refreshErr: apperror.Unauthenticated("Refresh token tidak valid.")},
			http.MethodPost, "/api/v1/auth/refresh", `{"refresh_token":"x"}`,
			false, 401, "UNAUTHENTICATED", false,
		},
		{
			"forgot-password throttled",
			&fakeAuthService{forgotErr: apperror.New(429, apperror.CodeTooManyRequests, "Terlalu banyak permintaan.")},
			http.MethodPost, "/api/v1/auth/forgot-password", `{"email":"a@b.com"}`,
			false, 429, "TOO_MANY_REQUESTS", false,
		},
		{
			"reset-password token invalid",
			&fakeAuthService{resetErr: apperror.Validation(map[string][]string{"email": {"Token reset password tidak valid."}})},
			http.MethodPost, "/api/v1/auth/reset-password",
			`{"email":"a@b.com","token":"t","password":"PasswordBaru123","password_confirmation":"PasswordBaru123"}`,
			false, 422, "VALIDATION_ERROR", true,
		},
		{
			"change-password current salah",
			&fakeAuthService{changeErr: apperror.Validation(map[string][]string{"current_password": {"Password yang diberikan tidak sesuai."}})},
			http.MethodPut, "/api/v1/auth/password",
			`{"current_password":"x","password":"PasswordBaru123","password_confirmation":"PasswordBaru123"}`,
			true, 422, "VALIDATION_ERROR", true,
		},
		{
			"me tidak ditemukan",
			&fakeAuthService{meErr: apperror.NotFound("Pengguna tidak ditemukan.")},
			http.MethodGet, "/api/v1/auth/me", "",
			true, 404, "NOT_FOUND", false,
		},
		{
			"logout error tak terduga",
			&fakeAuthService{logoutErr: errors.New("koneksi database terputus")},
			http.MethodPost, "/api/v1/auth/logout", `{}`,
			true, 500, "INTERNAL_SERVER_ERROR", false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			engine, manager := newTestEngine(t, tc.fake)

			token := ""
			if tc.withToken {
				token = accessToken(t, manager, testUserID, "staff")
			}

			w := doRequest(engine, tc.method, tc.path, tc.body, token)
			if w.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d (body: %s)", w.Code, tc.wantStatus, w.Body.String())
			}

			env := decodeEnvelope(t, w)
			if env.Status != "error" {
				t.Fatalf("envelope.status = %q, want error", env.Status)
			}
			if env.ErrorCode != tc.wantCode {
				t.Fatalf("error_code = %q, want %q", env.ErrorCode, tc.wantCode)
			}
			if tc.wantErrors {
				if len(env.Errors) == 0 {
					t.Fatalf("errors harus terisi untuk error validasi, got %v", env.Errors)
				}
			} else if env.Errors != nil {
				t.Fatalf("errors harus null untuk error umum, got %v", env.Errors)
			}
		})
	}
}

// -----------------------------------------------------------------------------
// Middleware meneruskan identitas user & payload ke service
// -----------------------------------------------------------------------------

func TestProtectedEndpointPassesAuthenticatedUser(t *testing.T) {
	fake := &fakeAuthService{}
	engine, manager := newTestEngine(t, fake)
	token := accessToken(t, manager, testUserID, "staff")

	if w := doRequest(engine, http.MethodGet, "/api/v1/auth/me", "", token); w.Code != http.StatusOK {
		t.Fatalf("GET /me status = %d, want 200 (body: %s)", w.Code, w.Body.String())
	}
	if fake.lastMeUserID != testUserID {
		t.Fatalf("user id diteruskan = %d, want %d", fake.lastMeUserID, testUserID)
	}

	body := `{"current_password":"password","password":"PasswordBaru123","password_confirmation":"PasswordBaru123"}`
	if w := doRequest(engine, http.MethodPut, "/api/v1/auth/password", body, token); w.Code != http.StatusOK {
		t.Fatalf("PUT /password status = %d, want 200 (body: %s)", w.Code, w.Body.String())
	}
	if fake.lastChangeID != testUserID {
		t.Fatalf("user id pada change password = %d, want %d", fake.lastChangeID, testUserID)
	}
	if fake.lastChange.Password != "PasswordBaru123" {
		t.Fatalf("payload password tidak diteruskan: %+v", fake.lastChange)
	}
}

func TestPublicEndpointsPassPayloadToService(t *testing.T) {
	fake := &fakeAuthService{}
	engine, _ := newTestEngine(t, fake)

	doRequest(engine, http.MethodPost, "/api/v1/auth/login",
		`{"username":"user@example.com","password":"password","device_name":"android"}`, "")
	if fake.lastLogin.Username != "user@example.com" || fake.lastLogin.DeviceName != "android" {
		t.Fatalf("payload login tidak diteruskan dengan benar: %+v", fake.lastLogin)
	}

	doRequest(engine, http.MethodPost, "/api/v1/auth/forgot-password", `{"email":"user@example.com"}`, "")
	if fake.lastForgot.Email != "user@example.com" {
		t.Fatalf("payload forgot-password tidak diteruskan: %+v", fake.lastForgot)
	}

	doRequest(engine, http.MethodPost, "/api/v1/auth/reset-password",
		`{"email":"user@example.com","token":"tok","password":"PasswordBaru123","password_confirmation":"PasswordBaru123"}`, "")
	if fake.lastReset.Token != "tok" || fake.lastReset.Email != "user@example.com" {
		t.Fatalf("payload reset-password tidak diteruskan: %+v", fake.lastReset)
	}
}
