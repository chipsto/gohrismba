// Command api adalah entrypoint HTTP server MBA HRIS API.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"mbahris-api/internal/config"
	"mbahris-api/internal/database"
	"mbahris-api/internal/handler"
	"mbahris-api/internal/models"
	"mbahris-api/internal/repository"
	"mbahris-api/internal/router"
	"mbahris-api/internal/service"
	"mbahris-api/internal/service/leave"
	"mbahris-api/internal/service/notification"
	"mbahris-api/pkg/jwt"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("gagal memuat konfigurasi", "error", err)
		os.Exit(1)
	}

	setupLogger(cfg.Log)

	slog.Info("menginisialisasi aplikasi",
		"app", cfg.App.Name,
		"env", cfg.App.Env,
		"debug", cfg.App.Debug,
	)

	db, err := database.Connect(cfg.Database)
	if err != nil {
		slog.Error("gagal terhubung ke database", "error", err)
		os.Exit(1)
	}
	defer func() {
		if cerr := database.Close(db); cerr != nil {
			slog.Error("gagal menutup koneksi database", "error", cerr)
		}
	}()

	// Wiring dependency: repository -> service -> handler -> router.
	jwtManager := jwt.NewManager(cfg.JWT.Secret, cfg.JWT.Issuer, cfg.JWT.AccessTTL, cfg.JWT.RefreshTTL)
	tokenStore := repository.NewMemoryTokenStore()
	userRepository := repository.NewUserRepository(db)
	passwordResetRepository := repository.NewPasswordResetRepository(db)

	authService := service.NewAuthService(service.AuthServiceConfig{
		Users:       userRepository,
		Tokens:      tokenStore,
		ResetTokens: passwordResetRepository,
		JWT:         jwtManager,
		Policy: service.PasswordPolicy{
			MinLength:     cfg.Auth.PasswordMinLength,
			ResetExpire:   cfg.Auth.PasswordResetExpire(),
			ResetThrottle: cfg.Auth.PasswordResetThrottle(),
		},
	})

	leaveRepository := repository.NewLeaveRepository(db)
	staffDirectoryRepository := repository.NewStaffDirectoryRepository(db)
	leaveService := leave.NewLeaveService(leaveRepository, staffDirectoryRepository, userRepository, cfg.HRIS)

	// Modul notifikasi (Fase 11). Tabel app_notifications & device_tokens bersifat
	// milik API Go; dibuat lewat migrasi SQL atau AutoMigrate (opt-in) saja.
	if cfg.Notify.AutoMigrate {
		if migrateErr := db.AutoMigrate(&models.Notification{}, &models.DeviceToken{}); migrateErr != nil {
			slog.Error("gagal menyiapkan tabel notifikasi", "error", migrateErr)
			os.Exit(1)
		}
		slog.Info("tabel notifikasi siap", "tables", "app_notifications, device_tokens")
	}

	pushSender, pushErr := notification.NewPushSender(cfg.Notify)
	if pushErr != nil {
		slog.Warn("gagal menyiapkan FCM, pengiriman push dinonaktifkan", "error", pushErr)
		pushSender = notification.NewLogSender("FCM tidak siap: " + pushErr.Error())
	}

	notificationService := notification.NewService(notification.ServiceConfig{
		Notifications: repository.NewNotificationRepository(db),
		Users:         userRepository,
		Push:          pushSender,
	})

	engine := router.New(router.Dependencies{
		Config:       cfg,
		Health:       handler.NewHealthHandler(db, cfg),
		Auth:         handler.NewAuthHandler(authService),
		Leave:        handler.NewLeaveHandler(leaveService),
		Notification: handler.NewNotificationHandler(notificationService),
		JWT:          jwtManager,
	})

	srv := &http.Server{
		Addr:         cfg.Server.Addr(),
		Handler:      engine,
		ReadTimeout:  cfg.Server.ReadTimeout,
		WriteTimeout: cfg.Server.WriteTimeout,
		IdleTimeout:  cfg.Server.IdleTimeout,
	}

	go func() {
		slog.Info("server berjalan", "addr", srv.Addr, "env", cfg.App.Env)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("server berhenti tak terduga", "error", err)
			os.Exit(1)
		}
	}()

	// Graceful shutdown.
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	slog.Info("menerima sinyal shutdown, menutup server...")

	ctx, cancel := context.WithTimeout(context.Background(), cfg.Server.ShutdownTimeout)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		slog.Error("graceful shutdown gagal", "error", err)
		os.Exit(1)
	}

	slog.Info("server berhenti dengan bersih")
}

// setupLogger mengonfigurasi slog berdasarkan LOG_LEVEL & LOG_FORMAT.
func setupLogger(cfg config.LogConfig) {
	level := slog.LevelInfo
	switch strings.ToLower(strings.TrimSpace(cfg.Level)) {
	case "debug":
		level = slog.LevelDebug
	case "warn", "warning":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	}

	opts := &slog.HandlerOptions{Level: level}

	var handler slog.Handler
	if strings.EqualFold(cfg.Format, "json") {
		handler = slog.NewJSONHandler(os.Stdout, opts)
	} else {
		handler = slog.NewTextHandler(os.Stdout, opts)
	}

	slog.SetDefault(slog.New(handler))
}
