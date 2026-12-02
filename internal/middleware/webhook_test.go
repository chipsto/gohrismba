package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestRequireWebhookSecret(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const secret = "s3cr3t"

	ok := func(c *gin.Context) { c.Status(http.StatusOK) }

	cases := []struct {
		name       string
		secret     string
		bearer     string
		xSecret    string
		wantStatus int
	}{
		{"bearer benar", secret, "Bearer s3cr3t", "", http.StatusOK},
		{"x-webhook-secret benar", secret, "", "s3cr3t", http.StatusOK},
		{"tanpa kredensial", secret, "", "", http.StatusUnauthorized},
		{"secret salah", secret, "Bearer salah", "", http.StatusUnauthorized},
		{"skema bukan bearer", secret, "Token s3cr3t", "", http.StatusUnauthorized},
		{"secret belum dikonfigurasi", "", "Bearer apa-saja", "", http.StatusServiceUnavailable},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := gin.New()
			r.POST("/hook", RequireWebhookSecret(tc.secret), ok)

			w := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/hook", nil)
			if tc.bearer != "" {
				req.Header.Set("Authorization", tc.bearer)
			}
			if tc.xSecret != "" {
				req.Header.Set("X-Webhook-Secret", tc.xSecret)
			}
			r.ServeHTTP(w, req)

			if w.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d (body: %s)", w.Code, tc.wantStatus, w.Body.String())
			}
		})
	}
}
