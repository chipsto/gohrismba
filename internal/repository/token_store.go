package repository

import (
	"sync"
	"time"
)

// TokenStore menyimpan daftar `jti` refresh token yang sudah di-revoke
// (rotation saat refresh, atau logout).
//
// Catatan: implementasi default bersifat in-memory sehingga daftar revoke hilang
// saat proses restart dan tidak dibagi antar-instance. Kontrak ini sengaja
// dipisah agar mudah diganti dengan Redis / tabel `refresh_tokens` milik Go
// pada fase hardening (API_BLUEPRINT_GO.md §4.1) tanpa mengubah service.
type TokenStore interface {
	// Revoke menandai sebuah refresh token (berdasarkan jti) tidak berlaku lagi.
	Revoke(jti string, expiresAt time.Time)
	// IsRevoked mengembalikan true bila jti sudah di-revoke.
	IsRevoked(jti string) bool
}

// MemoryTokenStore adalah implementasi TokenStore in-memory yang aman
// untuk dipakai bersama antar-goroutine.
type MemoryTokenStore struct {
	mu      sync.RWMutex
	revoked map[string]time.Time
}

// NewMemoryTokenStore membuat MemoryTokenStore kosong.
func NewMemoryTokenStore() *MemoryTokenStore {
	return &MemoryTokenStore{revoked: make(map[string]time.Time)}
}

// Revoke menandai jti sebagai revoked hingga waktu kadaluarsanya.
func (s *MemoryTokenStore) Revoke(jti string, expiresAt time.Time) {
	if jti == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	// Bersihkan entri yang sudah kadaluarsa agar map tidak tumbuh tanpa batas.
	now := time.Now()
	for key, exp := range s.revoked {
		if now.After(exp) {
			delete(s.revoked, key)
		}
	}

	if expiresAt.IsZero() {
		expiresAt = now.Add(24 * time.Hour)
	}
	s.revoked[jti] = expiresAt
}

// IsRevoked memeriksa apakah jti sudah di-revoke dan belum kadaluarsa.
func (s *MemoryTokenStore) IsRevoked(jti string) bool {
	if jti == "" {
		return false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()

	exp, ok := s.revoked[jti]
	if !ok {
		return false
	}
	if time.Now().After(exp) {
		return false
	}
	return true
}
