// Package handler menampung HTTP handler Gin. Handler hanya menangani lapisan
// HTTP (bind, validasi bentuk, format response); aturan bisnis berada di service.
package handler

import (
	"context"
	"net/http"
	"runtime"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"mbahris-api/internal/config"
	"mbahris-api/internal/database"
	"mbahris-api/internal/utils"
)

// HealthHandler mengelola endpoint health check.
type HealthHandler struct {
	db        *gorm.DB
	cfg       *config.Config
	startedAt time.Time
}

// NewHealthHandler membuat HealthHandler baru.
func NewHealthHandler(db *gorm.DB, cfg *config.Config) *HealthHandler {
	return &HealthHandler{
		db:        db,
		cfg:       cfg,
		startedAt: time.Now(),
	}
}

// databaseStatus menggambarkan kondisi koneksi database.
type databaseStatus struct {
	Driver string `json:"driver"`
	Status string `json:"status"`
	Error  string `json:"error,omitempty"`
}

// healthPayload adalah payload data health check.
type healthPayload struct {
	App           string         `json:"app"`
	Version       string         `json:"version"`
	Environment   string         `json:"environment"`
	ServerStatus  string         `json:"server_status"`
	GoVersion     string         `json:"go_version"`
	Database      databaseStatus `json:"database"`
	UptimeSeconds int64          `json:"uptime_seconds"`
	Time          string         `json:"time"`
}

// Check menangani GET /api/v1/health.
// Mengembalikan 200 bila server & database sehat, atau 503 bila database down.
func (h *HealthHandler) Check(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
	defer cancel()

	dbStatus := "up"
	dbErrMsg := ""
	if err := database.Ping(ctx, h.db); err != nil {
		dbStatus = "down"
		dbErrMsg = err.Error()
	}

	payload := healthPayload{
		App:          h.cfg.App.Name,
		Version:      h.cfg.App.Version,
		Environment:  h.cfg.App.Env,
		ServerStatus: "up",
		GoVersion:    runtime.Version(),
		Database: databaseStatus{
			Driver: h.cfg.Database.Connection,
			Status: dbStatus,
			Error:  dbErrMsg,
		},
		UptimeSeconds: int64(time.Since(h.startedAt).Seconds()),
		Time:          time.Now().Format(time.RFC3339),
	}

	if dbStatus != "up" {
		utils.ErrorWithData(c, http.StatusServiceUnavailable,
			"Koneksi database tidak tersedia.",
			utils.CodeServiceUnavailable,
			payload,
		)
		return
	}

	utils.OK(c, "Server dan database dalam kondisi sehat.", payload)
}
