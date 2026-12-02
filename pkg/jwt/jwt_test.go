package jwt

import (
	"testing"
	"time"
)

func TestGenerateAndParseAccess(t *testing.T) {
	m := NewManager("test-secret", "mbahris-api", time.Minute, time.Hour)

	token, expiresAt, err := m.GenerateAccess(42, []string{"admin", "staff"})
	if err != nil {
		t.Fatalf("GenerateAccess() error: %v", err)
	}
	if !expiresAt.After(time.Now()) {
		t.Fatal("expiresAt harus di masa depan")
	}

	claims, err := m.ParseExpected(token, TypeAccess)
	if err != nil {
		t.Fatalf("ParseExpected() error: %v", err)
	}
	uid, err := claims.UserID()
	if err != nil {
		t.Fatalf("UserID() error: %v", err)
	}
	if uid != 42 {
		t.Fatalf("user id = %d, want 42", uid)
	}
	if len(claims.Roles) != 2 || claims.Roles[0] != "admin" {
		t.Fatalf("roles = %v, want [admin staff]", claims.Roles)
	}
	if _, err := m.ParseExpected(token, TypeRefresh); err != ErrUnexpectedType {
		t.Fatalf("tipe token salah harus ErrUnexpectedType, got %v", err)
	}
}

func TestParseExpiredToken(t *testing.T) {
	// TTL access token negatif => token langsung kadaluarsa.
	m := NewManager("test-secret", "mbahris-api", -time.Minute, time.Hour)

	token, _, err := m.GenerateAccess(1, nil)
	if err != nil {
		t.Fatalf("GenerateAccess() error: %v", err)
	}
	if _, err := m.Parse(token); err != ErrExpiredToken {
		t.Fatalf("token kadaluarsa harus ErrExpiredToken, got %v", err)
	}
}

func TestParseWrongSecret(t *testing.T) {
	issuer := NewManager("secret-a", "mbahris-api", time.Minute, time.Hour)
	verifier := NewManager("secret-b", "mbahris-api", time.Minute, time.Hour)

	token, _, err := issuer.GenerateAccess(9, nil)
	if err != nil {
		t.Fatalf("GenerateAccess() error: %v", err)
	}
	if _, err := verifier.Parse(token); err != ErrInvalidToken {
		t.Fatalf("secret berbeda harus ErrInvalidToken, got %v", err)
	}
}

func TestGenerateRefreshRoundTrip(t *testing.T) {
	m := NewManager("test-secret", "mbahris-api", time.Minute, time.Hour)

	token, jti, _, err := m.GenerateRefresh(7)
	if err != nil {
		t.Fatalf("GenerateRefresh() error: %v", err)
	}
	if jti == "" {
		t.Fatal("jti tidak boleh kosong")
	}

	claims, err := m.ParseExpected(token, TypeRefresh)
	if err != nil {
		t.Fatalf("ParseExpected() error: %v", err)
	}
	if claims.ID != jti {
		t.Fatalf("jti = %q, want %q", claims.ID, jti)
	}
}
