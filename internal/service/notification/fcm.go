package notification

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	fcmScope          = "https://www.googleapis.com/auth/firebase.messaging"
	fcmEndpointFormat = "https://fcm.googleapis.com/v1/projects/%s/messages:send"
	fcmJWTGrantType   = "urn:ietf:params:oauth:grant-type:jwt-bearer"
	defaultTokenURI   = "https://oauth2.googleapis.com/token"
)

// fcmServiceAccount adalah subset service account JSON Google/Firebase.
type fcmServiceAccount struct {
	ProjectID   string `json:"project_id"`
	PrivateKey  string `json:"private_key"`
	ClientEmail string `json:"client_email"`
	TokenURI    string `json:"token_uri"`
}

// FCMSender mengirim push via Firebase Cloud Messaging HTTP v1 API.
// Token OAuth2 diperoleh dari service account (JWT RS256) dan di-cache.
type FCMSender struct {
	projectID   string
	clientEmail string
	tokenURI    string
	privateKey  *rsa.PrivateKey
	httpClient  *http.Client

	mu          sync.Mutex
	cachedToken string
	tokenExpiry time.Time
}

// NewFCMSender membuat FCMSender dari file kredensial service account.
// projectID opsional; bila kosong diambil dari field `project_id` file.
func NewFCMSender(credentialsPath, projectID string) (*FCMSender, error) {
	raw, err := os.ReadFile(credentialsPath)
	if err != nil {
		return nil, fmt.Errorf("notification: baca kredensial FCM: %w", err)
	}

	var account fcmServiceAccount
	if err := json.Unmarshal(raw, &account); err != nil {
		return nil, fmt.Errorf("notification: parse kredensial FCM: %w", err)
	}

	key, err := parseRSAPrivateKey(account.PrivateKey)
	if err != nil {
		return nil, err
	}

	if strings.TrimSpace(projectID) == "" {
		projectID = account.ProjectID
	}
	if strings.TrimSpace(projectID) == "" {
		return nil, errors.New("notification: project id FCM tidak diketahui")
	}
	if strings.TrimSpace(account.ClientEmail) == "" {
		return nil, errors.New("notification: client_email FCM kosong")
	}

	tokenURI := strings.TrimSpace(account.TokenURI)
	if tokenURI == "" {
		tokenURI = defaultTokenURI
	}

	return &FCMSender{
		projectID:   projectID,
		clientEmail: account.ClientEmail,
		tokenURI:    tokenURI,
		privateKey:  key,
		httpClient:  &http.Client{Timeout: 10 * time.Second},
	}, nil
}

// ProjectID mengembalikan project id Firebase yang dipakai.
func (s *FCMSender) ProjectID() string { return s.projectID }

// Send mengirim satu pesan ke satu token FCM.
func (s *FCMSender) Send(ctx context.Context, token string, msg PushMessage) DeliveryResult {
	if strings.TrimSpace(token) == "" {
		return DeliveryResult{Err: errNoToken}
	}

	accessToken, err := s.accessToken(ctx)
	if err != nil {
		return DeliveryResult{Err: err}
	}

	result, authFailed := s.sendOnce(ctx, accessToken, token, msg)
	if authFailed {
		// Token OAuth2 mungkin kadaluarsa → segarkan lalu coba sekali lagi.
		s.mu.Lock()
		s.cachedToken = ""
		s.mu.Unlock()

		if refreshed, refreshErr := s.accessToken(ctx); refreshErr == nil {
			result, _ = s.sendOnce(ctx, refreshed, token, msg)
		}
	}
	return result
}

func (s *FCMSender) sendOnce(ctx context.Context, accessToken, token string, msg PushMessage) (DeliveryResult, bool) {
	body := map[string]any{
		"message": map[string]any{
			"token": token,
			"notification": map[string]any{
				"title": msg.Title,
				"body":  msg.Body,
			},
			"data":    msg.Data,
			"android": map[string]any{"priority": "high"},
		},
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return DeliveryResult{Err: err}, false
	}

	endpoint := fmt.Sprintf(fcmEndpointFormat, s.projectID)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return DeliveryResult{Err: err}, false
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return DeliveryResult{Err: err}, false
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return DeliveryResult{Delivered: true}, false
	}

	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return DeliveryResult{Err: fmt.Errorf("notification: fcm auth gagal (%d)", resp.StatusCode)}, true
	}

	text := strings.TrimSpace(string(respBody))
	unregistered := resp.StatusCode == http.StatusNotFound ||
		strings.Contains(text, "UNREGISTERED") ||
		strings.Contains(text, "registration-token-not-registered")

	return DeliveryResult{
		Unregistered: unregistered,
		Err:          fmt.Errorf("notification: fcm error (%d): %s", resp.StatusCode, text),
	}, false
}

// accessToken mengembalikan token OAuth2 yang valid (dari cache bila belum kadaluarsa).
func (s *FCMSender) accessToken(ctx context.Context) (string, error) {
	s.mu.Lock()
	if s.cachedToken != "" && time.Now().Before(s.tokenExpiry) {
		token := s.cachedToken
		s.mu.Unlock()
		return token, nil
	}
	s.mu.Unlock()

	token, expiry, err := s.requestToken(ctx)
	if err != nil {
		return "", err
	}

	s.mu.Lock()
	s.cachedToken = token
	s.tokenExpiry = expiry
	s.mu.Unlock()
	return token, nil
}

// requestToken menukar JWT assertion service account menjadi access token OAuth2.
func (s *FCMSender) requestToken(ctx context.Context) (string, time.Time, error) {
	now := time.Now()
	assertion, err := s.signJWT(map[string]any{
		"iss":   s.clientEmail,
		"scope": fcmScope,
		"aud":   s.tokenURI,
		"iat":   now.Unix(),
		"exp":   now.Add(time.Hour).Unix(),
	})
	if err != nil {
		return "", time.Time{}, err
	}

	form := url.Values{}
	form.Set("grant_type", fcmJWTGrantType)
	form.Set("assertion", assertion)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.tokenURI, strings.NewReader(form.Encode()))
	if err != nil {
		return "", time.Time{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return "", time.Time{}, err
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", time.Time{}, fmt.Errorf("notification: oauth FCM gagal (%d): %s", resp.StatusCode, strings.TrimSpace(string(respBody)))
	}

	var payload struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.Unmarshal(respBody, &payload); err != nil {
		return "", time.Time{}, err
	}
	if payload.AccessToken == "" {
		return "", time.Time{}, errors.New("notification: access_token FCM kosong")
	}

	expiresIn := payload.ExpiresIn
	if expiresIn <= 0 {
		expiresIn = 3600
	}
	expiry := now.Add(time.Duration(expiresIn) * time.Second).Add(-60 * time.Second)
	return payload.AccessToken, expiry, nil
}

// signJWT menandatangani JWT (RS256) dengan private key service account.
func (s *FCMSender) signJWT(claims map[string]any) (string, error) {
	headerJSON, err := json.Marshal(map[string]string{"alg": "RS256", "typ": "JWT"})
	if err != nil {
		return "", err
	}
	claimsJSON, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}

	signingInput := base64.RawURLEncoding.EncodeToString(headerJSON) + "." +
		base64.RawURLEncoding.EncodeToString(claimsJSON)

	hashed := sha256.Sum256([]byte(signingInput))
	signature, err := rsa.SignPKCS1v15(rand.Reader, s.privateKey, crypto.SHA256, hashed[:])
	if err != nil {
		return "", err
	}

	return signingInput + "." + base64.RawURLEncoding.EncodeToString(signature), nil
}

// parseRSAPrivateKey mengurai private key PEM (PKCS8 maupun PKCS1).
func parseRSAPrivateKey(pemData string) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode([]byte(pemData))
	if block == nil {
		return nil, errors.New("notification: private_key FCM bukan PEM yang valid")
	}

	if key, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		rsaKey, ok := key.(*rsa.PrivateKey)
		if !ok {
			return nil, errors.New("notification: private_key FCM bukan RSA")
		}
		return rsaKey, nil
	}
	if key, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return key, nil
	}
	return nil, errors.New("notification: gagal mengurai private_key FCM")
}
