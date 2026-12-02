package middleware

import (
	"log/slog"

	"github.com/gin-gonic/gin"

	"mbahris-api/internal/utils"
)

// Recovery menangkap panic pada handler dan mengubahnya menjadi envelope error
// 500 yang konsisten (bukan crash server / halaman HTML).
func Recovery() gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if r := recover(); r != nil {
				slog.Error("panic_recovered",
					"error", r,
					"method", c.Request.Method,
					"path", c.Request.URL.Path,
				)
				utils.InternalServerError(c, utils.MessageInternalServerError, utils.CodeInternalServerError)
			}
		}()

		c.Next()
	}
}
