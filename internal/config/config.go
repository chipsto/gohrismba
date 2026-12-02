// Package config memuat seluruh konfigurasi aplikasi dari environment (.env).
//
// Nilai dibaca satu kali saat startup lalu dibagikan (immutable) ke seluruh
// lapisan aplikasi. File .env bersifat opsional pada runtime produksi karena
// nilai dapat disuplai langsung melalui environment variable.
package config

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

// Config adalah akar konfigurasi aplikasi.
type Config struct {
	App      AppConfig
	Server   ServerConfig
	Database DatabaseConfig
	JWT      JWTConfig
	Auth     AuthConfig
	HRIS     HRISConfig
	CORS     CORSConfig
	Log      LogConfig
	Notify   NotificationConfig
}

// AppConfig menampung identitas & preferensi umum aplikasi.
type AppConfig struct {
	Name     string
	Env      string
	Debug    bool
	Version  string
	Timezone string
}

// IsProduction menandakan aplikasi berjalan pada environment produksi.
func (a AppConfig) IsProduction() bool {
	return strings.EqualFold(a.Env, "production")
}

// ServerConfig menampung pengaturan HTTP server.
type ServerConfig struct {
	Host            string
	Port            string
	ReadTimeout     time.Duration
	WriteTimeout    time.Duration
	IdleTimeout     time.Duration
	ShutdownTimeout time.Duration
}

// Addr mengembalikan alamat listen host:port.
func (s ServerConfig) Addr() string {
	return fmt.Sprintf("%s:%s", s.Host, s.Port)
}

// DatabaseConfig menampung pengaturan koneksi database existing (Laravel).
type DatabaseConfig struct {
	Connection string

	// DSNOverride bila tidak kosong menimpa DSN hasil rakit dari field di bawah.
	DSNOverride string

	Host            string
	Port            string
	Database        string
	Username        string
	Password        string
	Charset         string
	Location        string
	SSLMode         string
	TimeZone        string
	LogLevel        string
	MaxIdleConns    int
	MaxOpenConns    int
	ConnMaxLifetime time.Duration
	ConnMaxIdleTime time.Duration
}

// DSN merakit Data Source Name sesuai driver yang dipilih.
func (d DatabaseConfig) DSN() string {
	if strings.TrimSpace(d.DSNOverride) != "" {
		return d.DSNOverride
	}

	switch strings.ToLower(d.Connection) {
	case "postgres", "pgsql":
		return fmt.Sprintf(
			"host=%s port=%s user=%s password=%s dbname=%s sslmode=%s TimeZone=%s",
			d.Host, d.Port, d.Username, d.Password, d.Database, d.SSLMode, d.TimeZone,
		)
	default: // mysql
		return fmt.Sprintf(
			"%s:%s@tcp(%s:%s)/%s?charset=%s&parseTime=True&loc=%s",
			d.Username, d.Password, d.Host, d.Port, d.Database, d.Charset, url.QueryEscape(d.Location),
		)
	}
}

// Loc mengembalikan *time.Location sesuai DB_LOCATION, dengan fallback
// ke time.Local bila zona waktu tidak dapat dimuat.
func (d DatabaseConfig) Loc() *time.Location {
	loc, err := time.LoadLocation(d.Location)
	if err != nil || loc == nil {
		return time.Local
	}
	return loc
}

// JWTConfig menampung parameter penerbitan & verifikasi token.
type JWTConfig struct {
	Secret     string
	Issuer     string
	AccessTTL  time.Duration
	RefreshTTL time.Duration
}

// AuthConfig menampung kebijakan autentikasi/password, meniru bagian
// `passwords.users` pada config/auth.php Laravel dan Password::defaults().
type AuthConfig struct {
	// PasswordMinLength = Password::defaults() (Laravel: minimal 8 karakter).
	PasswordMinLength int
	// PasswordResetExpireMinutes = passwords.users.expire (default 60 menit).
	PasswordResetExpireMinutes int
	// PasswordResetThrottleSeconds = passwords.users.throttle (default 60 detik).
	PasswordResetThrottleSeconds int
}

// PasswordResetExpire mengembalikan masa berlaku token reset password.
func (a AuthConfig) PasswordResetExpire() time.Duration {
	return time.Duration(a.PasswordResetExpireMinutes) * time.Minute
}

// PasswordResetThrottle mengembalikan jeda minimum antar-permintaan token reset.
func (a AuthConfig) PasswordResetThrottle() time.Duration {
	return time.Duration(a.PasswordResetThrottleSeconds) * time.Second
}

// HRISConfig menampung aturan bisnis yang disalin dari config/hris.php Laravel.
type HRISConfig struct {
	LeaveDefaultQuota    int
	LeaveAttachmentDisk  string
	LeaveMaxAttachmentKB int
	LeaveAllowedMimes    []string
	AttachmentBaseURL    string
	// LeaveAttachmentPath adalah direktori fisik penyimpanan lampiran
	// (disk `public` Laravel: storage/app/public).
	LeaveAttachmentPath string
}

// AttachmentURL membentuk URL publik lampiran memakai AttachmentBaseURL.
// Bila base kosong, dihasilkan path relatif `/storage/<path>`.
func (h HRISConfig) AttachmentURL(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return ""
	}

	base := strings.TrimRight(strings.TrimSpace(h.AttachmentBaseURL), "/")
	if base == "" {
		return "/storage/" + strings.TrimLeft(path, "/")
	}
	return base + "/" + strings.TrimLeft(path, "/")
}

// AllowsExtension memeriksa apakah ekstensi file termasuk yang diizinkan
// (meniru rule `mimes:` pada StoreLeaveRequestRequest Laravel).
func (h HRISConfig) AllowsExtension(ext string) bool {
	ext = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(ext), "."))
	if ext == "" {
		return false
	}
	for _, allowed := range h.LeaveAllowedMimes {
		if strings.ToLower(strings.TrimSpace(allowed)) == ext {
			return true
		}
	}
	return false
}

// CORSConfig menampung daftar origin yang diizinkan.
type CORSConfig struct {
	AllowedOrigins []string
}

// AllowsAllOrigins menandakan CORS terbuka untuk semua origin ("*").
func (c CORSConfig) AllowsAllOrigins() bool {
	return len(c.AllowedOrigins) == 1 && c.AllowedOrigins[0] == "*"
}

// LogConfig menampung pengaturan logger.
type LogConfig struct {
	Level  string
	Format string
}

// NotificationConfig menampung pengaturan fitur notifikasi (penerima webhook
// dari Laravel + pengiriman push ke FCM) sesuai API_BLUEPRINT_GO.md §6.7.
type NotificationConfig struct {
	// WebhookSecret = LARAVEL_WEBHOOK_SECRET: token Bearer yang wajib dikirim
	// Laravel pada header Authorization saat memanggil endpoint penerima.
	WebhookSecret string
	// PushEnabled = kill-switch pengiriman push (NOTIFICATION_PUSH_ENABLED).
	PushEnabled bool
	// FCMCredentialsPath = path service account JSON Firebase (HTTP v1).
	FCMCredentialsPath string
	// FCMProjectID = project id Firebase (opsional; diambil dari JSON bila kosong).
	FCMProjectID string
	// AutoMigrate = buat tabel app_notifications & device_tokens otomatis saat
	// startup (default false agar tidak mengubah skema existing).
	AutoMigrate bool
}

// PushConfigured menandakan pengiriman push ke FCM dapat dilakukan.
func (n NotificationConfig) PushConfigured() bool {
	return n.PushEnabled && strings.TrimSpace(n.FCMCredentialsPath) != ""
}

// WebhookConfigured menandakan secret webhook sudah diisi.
func (n NotificationConfig) WebhookConfigured() bool {
	return strings.TrimSpace(n.WebhookSecret) != ""
}

// Load membaca file .env (bila ada) lalu menyusun Config dari environment.
func Load() (*Config, error) {
	// .env bersifat opsional; pada produksi env dapat diset langsung.
	_ = godotenv.Load(".env", "env/.env")

	cfg := &Config{
		App: AppConfig{
			Name:     getEnv("APP_NAME", "MBA HRIS API"),
			Env:      getEnv("APP_ENV", "local"),
			Debug:    getEnvBool("APP_DEBUG", false),
			Version:  getEnv("APP_VERSION", "1.0.0"),
			Timezone: getEnv("APP_TIMEZONE", "Asia/Jakarta"),
		},
		Server: ServerConfig{
			Host:            getEnv("SERVER_HOST", "0.0.0.0"),
			Port:            getEnv("SERVER_PORT", "8080"),
			ReadTimeout:     getEnvDuration("SERVER_READ_TIMEOUT", 15*time.Second),
			WriteTimeout:    getEnvDuration("SERVER_WRITE_TIMEOUT", 15*time.Second),
			IdleTimeout:     getEnvDuration("SERVER_IDLE_TIMEOUT", 60*time.Second),
			ShutdownTimeout: getEnvDuration("SERVER_SHUTDOWN_TIMEOUT", 10*time.Second),
		},
		Database: DatabaseConfig{
			Connection:      getEnv("DB_CONNECTION", "mysql"),
			DSNOverride:     getEnv("DB_DSN", ""),
			Host:            getEnv("DB_HOST", "127.0.0.1"),
			Port:            getEnv("DB_PORT", "3306"),
			Database:        getEnv("DB_DATABASE", "mba_hris"),
			Username:        getEnv("DB_USERNAME", "root"),
			Password:        getEnv("DB_PASSWORD", ""),
			Charset:         getEnv("DB_CHARSET", "utf8mb4"),
			Location:        getEnv("DB_LOCATION", "Asia/Jakarta"),
			SSLMode:         getEnv("DB_SSLMODE", "disable"),
			TimeZone:        getEnv("DB_TIMEZONE", "Asia/Jakarta"),
			LogLevel:        getEnv("DB_LOG_LEVEL", "warn"),
			MaxIdleConns:    getEnvInt("DB_MAX_IDLE_CONNS", 10),
			MaxOpenConns:    getEnvInt("DB_MAX_OPEN_CONNS", 100),
			ConnMaxLifetime: getEnvDuration("DB_CONN_MAX_LIFETIME", time.Hour),
			ConnMaxIdleTime: getEnvDuration("DB_CONN_MAX_IDLE_TIME", 10*time.Minute),
		},
		JWT: JWTConfig{
			Secret:     getEnv("JWT_SECRET", ""),
			Issuer:     getEnv("JWT_ISSUER", "mbahris-api"),
			AccessTTL:  getEnvDuration("JWT_ACCESS_TTL", 30*time.Minute),
			RefreshTTL: getEnvDuration("JWT_REFRESH_TTL", 336*time.Hour),
		},
		Auth: AuthConfig{
			PasswordMinLength:            getEnvInt("AUTH_PASSWORD_MIN_LENGTH", 8),
			PasswordResetExpireMinutes:   getEnvInt("AUTH_PASSWORD_RESET_EXPIRE_MINUTES", 60),
			PasswordResetThrottleSeconds: getEnvInt("AUTH_PASSWORD_RESET_THROTTLE_SECONDS", 60),
		},
		HRIS: HRISConfig{
			LeaveDefaultQuota:    getEnvInt("HRIS_LEAVE_DEFAULT_QUOTA", 12),
			LeaveAttachmentDisk:  getEnv("HRIS_LEAVE_ATTACHMENT_DISK", "public"),
			LeaveMaxAttachmentKB: getEnvInt("HRIS_LEAVE_MAX_ATTACHMENT_KB", 2048),
			LeaveAllowedMimes:    getEnvSlice("HRIS_LEAVE_ALLOWED_MIMES", []string{"pdf", "jpg", "jpeg", "png"}),
			AttachmentBaseURL:    getEnv("HRIS_ATTACHMENT_BASE_URL", ""),
			LeaveAttachmentPath:  getEnv("HRIS_LEAVE_ATTACHMENT_PATH", "storage/app/public"),
		},
		CORS: CORSConfig{
			AllowedOrigins: getEnvSlice("CORS_ALLOWED_ORIGINS", []string{"*"}),
		},
		Log: LogConfig{
			Level:  getEnv("LOG_LEVEL", "info"),
			Format: getEnv("LOG_FORMAT", "text"),
		},
		Notify: NotificationConfig{
			WebhookSecret:      getEnv("LARAVEL_WEBHOOK_SECRET", ""),
			PushEnabled:        getEnvBool("NOTIFICATION_PUSH_ENABLED", true),
			FCMCredentialsPath: getEnv("FIREBASE_CREDENTIALS_PATH", ""),
			FCMProjectID:       getEnv("FIREBASE_PROJECT_ID", ""),
			AutoMigrate:        getEnvBool("NOTIFICATION_AUTO_MIGRATE", false),
		},
	}

	if err := cfg.validate(); err != nil {
		return nil, err
	}

	return cfg, nil
}

// validate memastikan konfigurasi wajib sudah terisi.
func (c *Config) validate() error {
	if strings.TrimSpace(c.Database.Connection) == "" {
		return fmt.Errorf("config: DB_CONNECTION wajib diisi")
	}

	switch strings.ToLower(c.Database.Connection) {
	case "mysql", "postgres", "pgsql":
	default:
		return fmt.Errorf("config: DB_CONNECTION %q tidak didukung (gunakan mysql atau postgres)", c.Database.Connection)
	}

	if strings.TrimSpace(c.Database.Database) == "" && strings.TrimSpace(c.Database.DSNOverride) == "" {
		return fmt.Errorf("config: DB_DATABASE atau DB_DSN wajib diisi")
	}

	if strings.TrimSpace(c.Server.Port) == "" {
		return fmt.Errorf("config: SERVER_PORT wajib diisi")
	}

	if strings.TrimSpace(c.JWT.Secret) == "" {
		return fmt.Errorf("config: JWT_SECRET wajib diisi")
	}

	return nil
}

// -----------------------------------------------------------------------------
// Helper pembaca environment
// -----------------------------------------------------------------------------

func getEnv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok {
		return strings.TrimSpace(v)
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	raw := getEnv(key, "")
	if raw == "" {
		return fallback
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	return v
}

func getEnvBool(key string, fallback bool) bool {
	raw := getEnv(key, "")
	if raw == "" {
		return fallback
	}
	v, err := strconv.ParseBool(raw)
	if err != nil {
		return fallback
	}
	return v
}

func getEnvDuration(key string, fallback time.Duration) time.Duration {
	raw := getEnv(key, "")
	if raw == "" {
		return fallback
	}
	v, err := time.ParseDuration(raw)
	if err != nil {
		return fallback
	}
	return v
}

func getEnvSlice(key string, fallback []string) []string {
	raw := getEnv(key, "")
	if raw == "" {
		return fallback
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	if len(out) == 0 {
		return fallback
	}
	return out
}
