package middleware

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"mbahris-api/pkg/jwt"
)

const middlewareTestSecret = "middleware-test-secret"

func testManager() *jwt.Manager {
	return jwt.NewManager(middlewareTestSecret, "mbahris-api-test", 15*time.Minute, time.Hour)
}

func parseBody(t *testing.T, w *httptest.ResponseRecorder) map[string]interface{} {
	t.Helper()
	var body map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("gagal decode body: %v (%s)", err, w.Body.String())
	}
	return body
}

// withRoles meniru efek middleware Auth dengan menaruh peran pada context.
func withRoles(roles []string) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Set(ContextRoles, roles)
		c.Next()
	}
}

func TestAuthRejectsMissingOrMalformedHeader(t *testing.T) {
	gin.SetMode(gin.TestMode)
	manager := testManager()

	r := gin.New()
	r.GET("/protected", Auth(manager), func(c *gin.Context) { c.Status(http.StatusOK) })

	cases := map[string]string{
		"tanpa header":    "",
		"skema salah":     "Token abc",
		"token kosong":    "Bearer ",
		"token bukan jwt": "Bearer not-a-jwt",
	}
	for name, header := range cases {
		t.Run(name, func(t *testing.T) {
			w := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/protected", nil)
			if header != "" {
				req.Header.Set("Authorization", header)
			}
			r.ServeHTTP(w, req)

			if w.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want 401 (body: %s)", w.Code, w.Body.String())
			}
			if code := parseBody(t, w)["error_code"]; code != "UNAUTHENTICATED" {
				t.Fatalf("error_code = %v, want UNAUTHENTICATED", code)
			}
		})
	}
}

func TestAuthInjectsUserIDAndRoles(t *testing.T) {
	gin.SetMode(gin.TestMode)
	manager := testManager()

	access, _, err := manager.GenerateAccess(77, []string{"admin", "staff"})
	if err != nil {
		t.Fatalf("GenerateAccess() error: %v", err)
	}

	var gotID uint64
	var gotRoles []string

	r := gin.New()
	r.GET("/protected", Auth(manager), func(c *gin.Context) {
		gotID, _ = GetUserID(c)
		gotRoles = GetRoles(c)
		c.Status(http.StatusOK)
	})

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	req.Header.Set("Authorization", "Bearer "+access)
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body: %s)", w.Code, w.Body.String())
	}
	if gotID != 77 {
		t.Fatalf("user id = %d, want 77", gotID)
	}
	if len(gotRoles) != 2 || gotRoles[0] != "admin" {
		t.Fatalf("roles = %v, want [admin staff]", gotRoles)
	}
}

func TestAuthRejectsRefreshTokenAsAccess(t *testing.T) {
	gin.SetMode(gin.TestMode)
	manager := testManager()

	refresh, _, _, err := manager.GenerateRefresh(1)
	if err != nil {
		t.Fatalf("GenerateRefresh() error: %v", err)
	}

	r := gin.New()
	r.GET("/protected", Auth(manager), func(c *gin.Context) { c.Status(http.StatusOK) })

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	req.Header.Set("Authorization", "Bearer "+refresh)
	r.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("refresh token dipakai sebagai access harus 401, got %d", w.Code)
	}
}

func TestRequireRoleAllowsAndDenies(t *testing.T) {
	gin.SetMode(gin.TestMode)

	ok := func(c *gin.Context) { c.Status(http.StatusOK) }

	r := gin.New()
	r.GET("/admin", withRoles([]string{"admin"}), RequireRole("super-admin", "admin"), ok)
	r.GET("/gm", withRoles([]string{"staff"}), RequireRole("general-manager"), ok)
	r.GET("/anon", RequireRole("admin"), ok)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/admin", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("role admin harus diizinkan, got %d", w.Code)
	}

	denied := httptest.NewRecorder()
	r.ServeHTTP(denied, httptest.NewRequest(http.MethodGet, "/gm", nil))
	if denied.Code != http.StatusForbidden {
		t.Fatalf("role staff harus ditolak, got %d", denied.Code)
	}
	if code := parseBody(t, denied)["error_code"]; code != "FORBIDDEN" {
		t.Fatalf("error_code = %v, want FORBIDDEN", code)
	}

	anon := httptest.NewRecorder()
	r.ServeHTTP(anon, httptest.NewRequest(http.MethodGet, "/anon", nil))
	if anon.Code != http.StatusForbidden {
		t.Fatalf("tanpa peran harus 403, got %d", anon.Code)
	}
}

func TestAuthThenRequireRoleChain(t *testing.T) {
	gin.SetMode(gin.TestMode)
	manager := testManager()

	access, _, err := manager.GenerateAccess(9, []string{"super-admin"})
	if err != nil {
		t.Fatalf("GenerateAccess() error: %v", err)
	}

	r := gin.New()
	r.GET("/users", Auth(manager), RequireRole("super-admin", "admin"), func(c *gin.Context) {
		id, _ := GetUserID(c)
		c.JSON(http.StatusOK, gin.H{"user_id": id})
	})

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/users", nil)
	req.Header.Set("Authorization", "Bearer "+access)
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body: %s)", w.Code, w.Body.String())
	}

	noToken := httptest.NewRecorder()
	r.ServeHTTP(noToken, httptest.NewRequest(http.MethodGet, "/users", nil))
	if noToken.Code != http.StatusUnauthorized {
		t.Fatalf("tanpa token harus 401, got %d", noToken.Code)
	}
}
