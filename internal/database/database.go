// Package database bertanggung jawab atas koneksi ke database existing (Laravel).
//
// API Go TIDAK menjalankan migrasi apa pun; ia hanya membaca/menulis ke tabel
// yang sudah dibuat oleh Laravel (lihat API_BLUEPRINT_GO.md §2).
package database

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"mbahris-api/internal/config"
)

// Connect membuka koneksi GORM, mengatur connection pool, lalu memverifikasi
// konektivitas dengan Ping sebelum dikembalikan.
func Connect(cfg config.DatabaseConfig) (*gorm.DB, error) {
	gormCfg := &gorm.Config{
		Logger:                 gormlogger.Default.LogMode(logLevel(cfg.LogLevel)),
		SkipDefaultTransaction: true,
		NowFunc: func() time.Time {
			return time.Now().In(cfg.Loc())
		},
		PrepareStmt: true,
	}

	var dialector gorm.Dialector
	switch strings.ToLower(cfg.Connection) {
	case "postgres", "pgsql":
		dialector = postgres.Open(cfg.DSN())
	default:
		dialector = mysql.Open(cfg.DSN())
	}

	db, err := gorm.Open(dialector, gormCfg)
	if err != nil {
		return nil, fmt.Errorf("database: gagal membuka koneksi %s: %w", cfg.Connection, err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("database: gagal mengambil *sql.DB: %w", err)
	}

	// Connection pooling (database/sql).
	sqlDB.SetMaxIdleConns(cfg.MaxIdleConns)
	sqlDB.SetMaxOpenConns(cfg.MaxOpenConns)
	sqlDB.SetConnMaxLifetime(cfg.ConnMaxLifetime)
	sqlDB.SetConnMaxIdleTime(cfg.ConnMaxIdleTime)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := sqlDB.PingContext(ctx); err != nil {
		return nil, fmt.Errorf("database: ping gagal: %w", err)
	}

	slog.Info("database terhubung",
		"driver", cfg.Connection,
		"host", cfg.Host,
		"port", cfg.Port,
		"database", cfg.Database,
		"max_open_conns", cfg.MaxOpenConns,
		"max_idle_conns", cfg.MaxIdleConns,
		"conn_max_lifetime", cfg.ConnMaxLifetime.String(),
	)

	return db, nil
}

// Ping memverifikasi koneksi database masih hidup (dipakai health check).
func Ping(ctx context.Context, db *gorm.DB) error {
	if db == nil {
		return fmt.Errorf("database: koneksi belum diinisialisasi")
	}
	sqlDB, err := db.DB()
	if err != nil {
		return err
	}
	return sqlDB.PingContext(ctx)
}

// Close menutup seluruh koneksi ke database.
func Close(db *gorm.DB) error {
	if db == nil {
		return nil
	}
	sqlDB, err := db.DB()
	if err != nil {
		return err
	}
	return sqlDB.Close()
}

// logLevel memetakan DB_LOG_LEVEL ke logger GORM.
func logLevel(level string) gormlogger.LogLevel {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "silent":
		return gormlogger.Silent
	case "error":
		return gormlogger.Error
	case "info":
		return gormlogger.Info
	default: // warn
		return gormlogger.Warn
	}
}
