package middleware

import (
	"strings"

	"github.com/gin-gonic/gin"

	"mbahris-api/internal/utils"
	"mbahris-api/pkg/jwt"
)

// Kunci context yang di-set oleh middleware Auth.
const (
	ContextUserID = "auth.user_id"
	ContextRoles  = "auth.roles"
	ContextClaims = "auth.claims"
)

// Auth memverifikasi Bearer Access Token pada header Authorization.
//
// Bila valid, middleware menyisipkan `user_id`, daftar `roles`, dan seluruh
// `claims` ke context request sehingga handler berikutnya dapat membacanya
// melalui GetUserID / GetRoles. Token bersifat stateless: keaktifan user
// divalidasi ulang di endpoint yang membutuhkannya (mis. /auth/me).
func Auth(manager *jwt.Manager) gin.HandlerFunc {
	return func(c *gin.Context) {
		token, ok := bearerToken(c)
		if !ok {
			utils.Unauthorized(c, utils.MessageUnauthenticated, utils.CodeUnauthenticated)
			return
		}

		claims, err := manager.ParseExpected(token, jwt.TypeAccess)
		if err != nil {
			utils.Unauthorized(c, utils.MessageUnauthenticated, utils.CodeUnauthenticated)
			return
		}

		userID, err := claims.UserID()
		if err != nil {
			utils.Unauthorized(c, utils.MessageUnauthenticated, utils.CodeUnauthenticated)
			return
		}

		c.Set(ContextUserID, userID)
		c.Set(ContextRoles, claims.Roles)
		c.Set(ContextClaims, claims)

		c.Next()
	}
}

// bearerToken mengekstrak token dari header `Authorization: Bearer <token>`.
func bearerToken(c *gin.Context) (string, bool) {
	header := strings.TrimSpace(c.GetHeader("Authorization"))
	if header == "" {
		return "", false
	}

	parts := strings.SplitN(header, " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return "", false
	}

	token := strings.TrimSpace(parts[1])
	if token == "" {
		return "", false
	}
	return token, true
}

// GetUserID mengambil user id yang sudah terautentikasi dari context.
func GetUserID(c *gin.Context) (uint64, bool) {
	value, exists := c.Get(ContextUserID)
	if !exists {
		return 0, false
	}
	id, ok := value.(uint64)
	return id, ok
}

// GetRoles mengambil daftar peran user dari context.
func GetRoles(c *gin.Context) []string {
	value, exists := c.Get(ContextRoles)
	if !exists {
		return nil
	}
	roles, _ := value.([]string)
	return roles
}

// GetClaims mengambil seluruh claims token dari context.
func GetClaims(c *gin.Context) (*jwt.Claims, bool) {
	value, exists := c.Get(ContextClaims)
	if !exists {
		return nil, false
	}
	claims, ok := value.(*jwt.Claims)
	return claims, ok
}

// UserHasRole memeriksa apakah user pada request memiliki salah satu peran.
func UserHasRole(c *gin.Context, roles ...string) bool {
	current := GetRoles(c)
	for _, have := range current {
		for _, want := range roles {
			if have == want {
				return true
			}
		}
	}
	return false
}

// RequireRole membatasi akses hanya untuk role tertentu (RBAC).
//
// Harus dipasang SETELAH middleware Auth karena membaca peran dari context.
// Bila peran tidak memenuhi, mengembalikan 403 FORBIDDEN.
func RequireRole(roles ...string) gin.HandlerFunc {
	allowed := make([]string, 0, len(roles))
	for _, role := range roles {
		if trimmed := strings.TrimSpace(role); trimmed != "" {
			allowed = append(allowed, trimmed)
		}
	}

	return func(c *gin.Context) {
		if !UserHasRole(c, allowed...) {
			utils.Forbidden(c, utils.MessageForbidden, utils.CodeForbidden)
			return
		}
		c.Next()
	}
}
