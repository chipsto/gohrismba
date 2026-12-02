// Package router mendefinisikan seluruh rute /api/v1 beserta middleware-nya.
package router

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"mbahris-api/internal/config"
	"mbahris-api/internal/handler"
	"mbahris-api/internal/middleware"
	"mbahris-api/internal/models"
	"mbahris-api/internal/utils"
	"mbahris-api/pkg/jwt"
)

// Dependencies menampung seluruh dependensi yang dibutuhkan router.
type Dependencies struct {
	Config       *config.Config
	Health       *handler.HealthHandler
	Auth         *handler.AuthHandler
	Leave        *handler.LeaveHandler
	Notification *handler.NotificationHandler
	JWT          *jwt.Manager
}

// New menyusun engine Gin lengkap dengan middleware global dan rute.
//
// Modul yang belum diimplementasikan (dashboard, profile, users, divisions,
// sub-divisions, organization, leaves) akan didaftarkan pada group /api/v1
// sesuai API_BLUEPRINT_GO.md §5.
func New(deps Dependencies) *gin.Engine {
	cfg := deps.Config
	if cfg.App.Debug {
		gin.SetMode(gin.DebugMode)
	} else {
		gin.SetMode(gin.ReleaseMode)
	}

	engine := gin.New()

	// Middleware global (urutan: recovery -> logger -> CORS).
	engine.Use(middleware.Recovery())
	engine.Use(middleware.RequestLogger())
	engine.Use(middleware.CORS(cfg.CORS))

	// 404 & 405 dikembalikan dalam envelope standar.
	engine.NoRoute(func(c *gin.Context) {
		utils.Error(c, http.StatusNotFound, "Endpoint tidak ditemukan.", utils.CodeNotFound)
	})
	engine.HandleMethodNotAllowed = true
	engine.NoMethod(func(c *gin.Context) {
		utils.Error(c, http.StatusMethodNotAllowed, "Method tidak diizinkan untuk endpoint ini.", utils.CodeMethodNotAllowed)
	})

	authRequired := middleware.Auth(deps.JWT)

	v1 := engine.Group("/api/v1")
	{
		v1.GET("/health", deps.Health.Check)

		// --- Fase 2 : Auth (login, refresh, me, logout, password) ---
		auth := v1.Group("/auth")
		{
			// Publik
			auth.POST("/login", deps.Auth.Login)
			auth.POST("/refresh", deps.Auth.Refresh)
			auth.POST("/forgot-password", deps.Auth.ForgotPassword)
			auth.POST("/reset-password", deps.Auth.ResetPassword)

			// Butuh Bearer token (middleware Auth)
			auth.POST("/logout", authRequired, deps.Auth.Logout)
			auth.GET("/me", authRequired, deps.Auth.Me)
			auth.PUT("/password", authRequired, deps.Auth.ChangePassword)
		}

		// --- Fase 4-5 : Leaves ---
		// Catatan: seluruh path statis didaftarkan SEBELUM "/:id" agar tidak bentrok.
		leaves := v1.Group("/leaves", authRequired)
		{
			leaves.GET("/types", deps.Leave.Types)
			leaves.GET("/balance", deps.Leave.Balance)
			leaves.GET("/colleagues", deps.Leave.Colleagues)
			leaves.GET("/approvals",
				middleware.RequireRole(models.LeaveApprovalViewerRoles...),
				deps.Leave.Approvals,
			)
			leaves.GET("/all",
				middleware.RequireRole(models.UserManagerRoles...),
				deps.Leave.All,
			)

			leaves.GET("", deps.Leave.Index)
			leaves.POST("", deps.Leave.Store)

			leaves.GET("/:id", deps.Leave.Show)
			leaves.PATCH("/:id/decide",
				middleware.RequireRole(models.LeaveApproverRoles...),
				deps.Leave.Decide,
			)
		}

		// --- Fase 3 : Dashboard, Profile, Organization (read) ---
		// --- Fase 6 : Users CRUD ---
		// --- Fase 7 : Divisions & Sub-Divisions CRUD ---

		// --- Fase 11 : Notifikasi (penerima webhook Laravel + in-app Android) ---
		if deps.Notification != nil {
			// Penerima webhook dari Laravel — diamankan oleh secret internal
			// (LARAVEL_WEBHOOK_SECRET), BUKAN JWT pengguna.
			v1.POST("/internal/notifications",
				middleware.RequireWebhookSecret(cfg.Notify.WebhookSecret),
				deps.Notification.Receive,
			)

			notifications := v1.Group("/notifications", authRequired)
			{
				notifications.GET("", deps.Notification.List)
				notifications.GET("/unread-count", deps.Notification.UnreadCount)
				notifications.POST("/read-all", deps.Notification.MarkAllRead)
				notifications.PATCH("/:id/read", deps.Notification.MarkRead)
			}

			deviceTokens := v1.Group("/device-tokens", authRequired)
			{
				deviceTokens.POST("", deps.Notification.RegisterDeviceToken)
				deviceTokens.DELETE("", deps.Notification.UnregisterDeviceToken)
			}
		}
	}

	return engine
}
