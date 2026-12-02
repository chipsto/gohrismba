// Package notification menampung aturan bisnis fitur notifikasi: penerima
// webhook dari Laravel (API_BLUEPRINT_GO.md §6.7), penyimpanan riwayat in-app,
// manajemen device token FCM, dan pengiriman push ke Firebase Cloud Messaging.
package notification

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"mbahris-api/internal/config"
)

// PushMessage adalah payload yang dikirim ke satu perangkat.
type PushMessage struct {
	Title string
	Body  string
	// Data harus bernilai string (batasan FCM).
	Data map[string]string
}

// DeliveryResult menampung hasil pengiriman ke satu token.
type DeliveryResult struct {
	Delivered    bool
	Unregistered bool // token tidak lagi valid → sebaiknya dihapus dari DB
	Err          error
}

// PushSender mengirim satu pesan ke satu device token.
type PushSender interface {
	Send(ctx context.Context, token string, msg PushMessage) DeliveryResult
}

// logSender dipakai bila FCM tidak dikonfigurasi / dinonaktifkan: push tidak
// benar-benar dikirim, hanya dicatat (kill-switch). Tidak mengembalikan error
// agar status push pada riwayat tetap "belum terkirim" tanpa noise.
type logSender struct {
	reason string
}

// NewLogSender membuat PushSender yang hanya mencatat (tanpa kirim).
func NewLogSender(reason string) PushSender {
	return &logSender{reason: reason}
}

func (s *logSender) Send(_ context.Context, token string, msg PushMessage) DeliveryResult {
	slog.Info("push_skipped", "reason", s.reason, "token_suffix", tokenSuffix(token), "title", msg.Title)
	return DeliveryResult{Delivered: false}
}

// NewPushSender memilih implementasi PushSender sesuai konfigurasi:
//   - FCM HTTP v1 bila FIREBASE_CREDENTIALS_PATH diisi & push diaktifkan;
//   - logSender (kill-switch) bila tidak.
func NewPushSender(cfg config.NotificationConfig) (PushSender, error) {
	if !cfg.PushEnabled {
		return NewLogSender("push dinonaktifkan (NOTIFICATION_PUSH_ENABLED=false)"), nil
	}
	if strings.TrimSpace(cfg.FCMCredentialsPath) == "" {
		return NewLogSender("FIREBASE_CREDENTIALS_PATH belum diisi"), nil
	}
	sender, err := NewFCMSender(cfg.FCMCredentialsPath, cfg.FCMProjectID)
	if err != nil {
		return nil, err
	}
	slog.Info("push FCM aktif", "project_id", sender.ProjectID())
	return sender, nil
}

// tokenSuffix mengembalikan beberapa karakter terakhir token (untuk log aman).
func tokenSuffix(token string) string {
	if len(token) <= 6 {
		return token
	}
	return token[len(token)-6:]
}

// errNoToken menandakan token kosong pada saat pengiriman.
var errNoToken = errors.New("notification: device token kosong")
