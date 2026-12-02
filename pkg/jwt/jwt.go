// Package jwt menampung helper sign/verify Access & Refresh token (HS256)
// sesuai API_BLUEPRINT_GO.md §4.1.
//
// Access token : sub(user_id), roles, exp, iat, typ=access (umur pendek).
// Refresh token: sub(user_id), jti, exp, iat, typ=refresh (umur panjang).
package jwt

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// Tipe token pada claim `typ`.
const (
	TypeAccess  = "access"
	TypeRefresh = "refresh"
)

// Error domain JWT.
var (
	ErrInvalidToken   = errors.New("jwt: token tidak valid")
	ErrExpiredToken   = errors.New("jwt: token telah kadaluarsa")
	ErrUnexpectedType = errors.New("jwt: tipe token tidak sesuai")
	ErrMissingSubject = errors.New("jwt: subjek token tidak ada")
)

// Claims adalah klaim token yang dipakai aplikasi.
type Claims struct {
	Roles []string `json:"roles,omitempty"`
	Type  string   `json:"typ"`
	jwt.RegisteredClaims
}

// UserID mengembalikan user id dari claim `sub`.
func (c *Claims) UserID() (uint64, error) {
	if c.Subject == "" {
		return 0, ErrMissingSubject
	}
	return strconv.ParseUint(c.Subject, 10, 64)
}

// Manager menandatangani & memverifikasi token.
type Manager struct {
	secret     []byte
	issuer     string
	accessTTL  time.Duration
	refreshTTL time.Duration
}

// NewManager membuat Manager baru.
func NewManager(secret, issuer string, accessTTL, refreshTTL time.Duration) *Manager {
	return &Manager{
		secret:     []byte(secret),
		issuer:     issuer,
		accessTTL:  accessTTL,
		refreshTTL: refreshTTL,
	}
}

// AccessTTL mengembalikan umur access token.
func (m *Manager) AccessTTL() time.Duration { return m.accessTTL }

// RefreshTTL mengembalikan umur refresh token.
func (m *Manager) RefreshTTL() time.Duration { return m.refreshTTL }

// GenerateAccess menerbitkan access token untuk user beserta daftar perannya.
func (m *Manager) GenerateAccess(userID uint64, roles []string) (string, time.Time, error) {
	now := time.Now()
	expiresAt := now.Add(m.accessTTL)
	claims := Claims{
		Roles: roles,
		Type:  TypeAccess,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   strconv.FormatUint(userID, 10),
			Issuer:    m.issuer,
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(expiresAt),
		},
	}
	token, err := m.sign(claims)
	if err != nil {
		return "", time.Time{}, err
	}
	return token, expiresAt, nil
}

// GenerateRefresh menerbitkan refresh token dengan `jti` unik (untuk rotasi/revoke).
func (m *Manager) GenerateRefresh(userID uint64) (string, string, time.Time, error) {
	now := time.Now()
	expiresAt := now.Add(m.refreshTTL)
	jti, err := randomID()
	if err != nil {
		return "", "", time.Time{}, err
	}
	claims := Claims{
		Type: TypeRefresh,
		RegisteredClaims: jwt.RegisteredClaims{
			ID:        jti,
			Subject:   strconv.FormatUint(userID, 10),
			Issuer:    m.issuer,
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(expiresAt),
		},
	}
	token, err := m.sign(claims)
	if err != nil {
		return "", "", time.Time{}, err
	}
	return token, jti, expiresAt, nil
}

// Parse memverifikasi token dan mengembalikan Claims-nya.
func (m *Manager) Parse(tokenString string) (*Claims, error) {
	claims := &Claims{}
	parser := jwt.NewParser(jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}))

	_, err := parser.ParseWithClaims(tokenString, claims, func(t *jwt.Token) (interface{}, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("jwt: metode signing tidak didukung: %v", t.Header["alg"])
		}
		return m.secret, nil
	})
	if err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			return nil, ErrExpiredToken
		}
		return nil, ErrInvalidToken
	}
	return claims, nil
}

// ParseExpected memverifikasi token dan memastikan tipe-nya sesuai.
func (m *Manager) ParseExpected(tokenString, expectedType string) (*Claims, error) {
	claims, err := m.Parse(tokenString)
	if err != nil {
		return nil, err
	}
	if claims.Type != expectedType {
		return nil, ErrUnexpectedType
	}
	return claims, nil
}

func (m *Manager) sign(claims Claims) (string, error) {
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(m.secret)
}

// randomID menghasilkan nilai hex acak 16 byte untuk `jti`.
func randomID() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}
