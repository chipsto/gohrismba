package middleware

import (
	"crypto/subtle"
	"strings"

	"github.com/gin-gonic/gin"

	"mbahris-api/internal/utils"
)

// RequireWebhookSecret memvalidasi token rahasia pada endpoint penerima
// notifikasi dari Laravel (API_BLUEPRINT_GO.md §6.7). Menerima
// `Authorization: Bearer <secret>` (dikirim Laravel) atau header
// `X-Webhook-Secret`.
//
// Bila secret belum dikonfigurasi (kosong), endpoint ditolak dengan 503 agar
// tidak pernah terbuka tanpa autentikasi.
func RequireWebhookSecret(secret string) gin.HandlerFunc {
	expected := strings.TrimSpace(secret)

	return func(c *gin.Context) {
		if expected == "" {
			utils.ServiceUnavailable(c, "Endpoint notifikasi belum dikonfigurasi (LARAVEL_WEBHOOK_SECRET kosong).", utils.CodeServiceUnavailable)
			return
		}

		provided := extractWebhookSecret(c)
		if provided == "" || subtle.ConstantTimeCompare([]byte(provided), []byte(expected)) != 1 {
			utils.Unauthorized(c, "Token webhook tidak valid.", utils.CodeUnauthenticated)
			return
		}

		c.Next()
	}
}

// extractWebhookSecret mengambil token dari header X-Webhook-Secret atau
// Authorization: Bearer <token>.
func extractWebhookSecret(c *gin.Context) string {
	if value := strings.TrimSpace(c.GetHeader("X-Webhook-Secret")); value != "" {
		return value
	}

	auth := strings.TrimSpace(c.GetHeader("Authorization"))
	parts := strings.SplitN(auth, " ", 2)
	if len(parts) == 2 && strings.EqualFold(parts[0], "Bearer") {
		return strings.TrimSpace(parts[1])
	}
	return ""
}
