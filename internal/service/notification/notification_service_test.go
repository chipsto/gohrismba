package notification

import (
	"context"
	"errors"
	"testing"
	"time"

	"mbahris-api/internal/dto"
	"mbahris-api/internal/models"
	"mbahris-api/internal/repository"
	"mbahris-api/pkg/apperror"
	"mbahris-api/pkg/pagination"
)

// fakeNotificationRepo adalah implementasi in-memory repository.NotificationRepository.
type fakeNotificationRepo struct {
	byID    map[uint64]*models.Notification
	byEvent map[string]uint64
	tokens  map[string]*models.DeviceToken
	nextID  uint64
}

func newFakeNotificationRepo() *fakeNotificationRepo {
	return &fakeNotificationRepo{
		byID:    map[uint64]*models.Notification{},
		byEvent: map[string]uint64{},
		tokens:  map[string]*models.DeviceToken{},
	}
}

func (f *fakeNotificationRepo) Create(_ context.Context, n *models.Notification) error {
	if _, exists := f.byEvent[n.EventID]; exists {
		return repository.ErrNotFound // simulasi konflik unik event_id
	}
	f.nextID++
	n.ID = f.nextID
	n.CreatedAt = time.Now()
	f.byID[n.ID] = n
	f.byEvent[n.EventID] = n.ID
	return nil
}

func (f *fakeNotificationRepo) FindByEventID(_ context.Context, eventID string) (*models.Notification, error) {
	id, ok := f.byEvent[eventID]
	if !ok {
		return nil, repository.ErrNotFound
	}
	return f.byID[id], nil
}

func (f *fakeNotificationRepo) FindByIDForUser(_ context.Context, userID, id uint64) (*models.Notification, error) {
	n, ok := f.byID[id]
	if !ok || n.UserID != userID {
		return nil, repository.ErrNotFound
	}
	return n, nil
}

func (f *fakeNotificationRepo) ListForUser(_ context.Context, userID uint64, unreadOnly bool, _ pagination.Params) ([]models.Notification, int64, error) {
	rows := []models.Notification{}
	for _, n := range f.byID {
		if n.UserID != userID {
			continue
		}
		if unreadOnly && n.ReadAt != nil {
			continue
		}
		rows = append(rows, *n)
	}
	return rows, int64(len(rows)), nil
}

func (f *fakeNotificationRepo) CountUnread(_ context.Context, userID uint64) (int64, error) {
	var count int64
	for _, n := range f.byID {
		if n.UserID == userID && n.ReadAt == nil {
			count++
		}
	}
	return count, nil
}

func (f *fakeNotificationRepo) MarkRead(_ context.Context, userID, id uint64, at time.Time) (bool, error) {
	n, ok := f.byID[id]
	if !ok || n.UserID != userID || n.ReadAt != nil {
		return false, nil
	}
	t := at
	n.ReadAt = &t
	return true, nil
}

func (f *fakeNotificationRepo) MarkAllRead(_ context.Context, userID uint64, at time.Time) (int64, error) {
	var count int64
	for _, n := range f.byID {
		if n.UserID == userID && n.ReadAt == nil {
			t := at
			n.ReadAt = &t
			count++
		}
	}
	return count, nil
}

func (f *fakeNotificationRepo) UpdatePushStatus(_ context.Context, id uint64, pushedAt *time.Time, pushError *string) error {
	n, ok := f.byID[id]
	if !ok {
		return nil
	}
	n.PushedAt = pushedAt
	n.PushError = pushError
	return nil
}

func (f *fakeNotificationRepo) UpsertDeviceToken(_ context.Context, token *models.DeviceToken) error {
	stored := *token
	f.nextID++
	stored.ID = f.nextID
	f.tokens[token.Token] = &stored
	return nil
}

func (f *fakeNotificationRepo) TokensForUser(_ context.Context, userID uint64) ([]models.DeviceToken, error) {
	out := []models.DeviceToken{}
	for _, t := range f.tokens {
		if t.UserID == userID {
			out = append(out, *t)
		}
	}
	return out, nil
}

func (f *fakeNotificationRepo) DeleteDeviceToken(_ context.Context, userID uint64, token string) (int64, error) {
	if t, ok := f.tokens[token]; ok && t.UserID == userID {
		delete(f.tokens, token)
		return 1, nil
	}
	return 0, nil
}

func (f *fakeNotificationRepo) DeleteDeviceTokenByToken(_ context.Context, token string) error {
	delete(f.tokens, token)
	return nil
}

// fakeUserRepo adalah implementasi minimal repository.UserRepository.
type fakeUserRepo struct {
	users map[uint64]*models.User
}

func (f *fakeUserRepo) FindByID(_ context.Context, id uint64) (*models.User, error) {
	if u, ok := f.users[id]; ok {
		return u, nil
	}
	return nil, repository.ErrNotFound
}

func (f *fakeUserRepo) FindByUsername(_ context.Context, username string) (*models.User, error) {
	for _, u := range f.users {
		if u.Username != nil && *u.Username == username {
			return u, nil
		}
	}
	return nil, repository.ErrNotFound
}

func (f *fakeUserRepo) FindByEmail(_ context.Context, email string) (*models.User, error) {
	for _, u := range f.users {
		if u.Email != nil && *u.Email == email {
			return u, nil
		}
	}
	return nil, repository.ErrNotFound
}

func (f *fakeUserRepo) UpdateLastLogin(context.Context, uint64, time.Time) error    { return nil }
func (f *fakeUserRepo) UpdatePassword(context.Context, uint64, string) error        { return nil }
func (f *fakeUserRepo) ResetPassword(context.Context, uint64, string, string) error { return nil }
func (f *fakeUserRepo) RoleNames(context.Context, uint64) ([]string, error)         { return nil, nil }

// fakePushSender mencatat pengiriman & bisa menandai token sebagai unregistered.
type fakePushSender struct {
	deliver      bool
	sent         []string
	unregistered map[string]bool
}

func (f *fakePushSender) Send(_ context.Context, token string, _ PushMessage) DeliveryResult {
	if f.unregistered[token] {
		return DeliveryResult{Unregistered: true}
	}
	f.sent = append(f.sent, token)
	return DeliveryResult{Delivered: f.deliver}
}

// newTestService menyiapkan service dengan fake repo + user Budi (id=7, username 1001).
func newTestService() (NotificationService, *fakeNotificationRepo, *fakePushSender) {
	repo := newFakeNotificationRepo()
	push := &fakePushSender{deliver: true, unregistered: map[string]bool{}}
	username := "1001"
	email := "budi@x.id"
	users := &fakeUserRepo{users: map[uint64]*models.User{
		7: {ID: 7, Name: "Budi", Username: &username, Email: &email},
	}}

	svc := NewService(ServiceConfig{Notifications: repo, Users: users, Push: push})
	return svc, repo, push
}

func sampleWebhook() dto.WebhookNotificationRequest {
	return dto.WebhookNotificationRequest{
		EventID:   "leave:9:APPROVED:1700000000",
		Event:     "leave.approved",
		Reference: &dto.WebhookReference{Type: "leave_request", ID: 9},
		Recipient: dto.WebhookRecipient{UserID: 7, Username: "1001"},
		Title:     "Pengajuan Cuti Disetujui",
		Body:      "Pengajuan cuti 12 Jan 2026 – 13 Jan 2026 telah disetujui penuh.",
		Data: map[string]any{
			"leave_request_id": float64(9),
			"status":           "APPROVED",
			"deep_link":        "mbahris://leave/9",
		},
	}
}

func TestReceiveStoresAndForwardsPush(t *testing.T) {
	svc, repo, push := newTestService()

	if _, err := svc.RegisterDeviceToken(context.Background(), 7, dto.RegisterDeviceTokenRequest{
		Token: "fcm-token-budi", Platform: "android",
	}); err != nil {
		t.Fatalf("RegisterDeviceToken() error: %v", err)
	}

	response, duplicate, err := svc.Receive(context.Background(), sampleWebhook(), "")
	if err != nil {
		t.Fatalf("Receive() error: %v", err)
	}
	if duplicate {
		t.Fatal("event baru tidak boleh dianggap duplikat")
	}
	if response.ReferenceType == nil || *response.ReferenceType != "leave_request" {
		t.Fatalf("reference_type = %v, want leave_request", response.ReferenceType)
	}
	if response.Data["status"] != "APPROVED" {
		t.Fatalf("data.status = %v, want APPROVED", response.Data["status"])
	}
	if len(push.sent) != 1 || push.sent[0] != "fcm-token-budi" {
		t.Fatalf("push terkirim = %v, want [fcm-token-budi]", push.sent)
	}
	if stored := repo.byID[response.ID]; stored == nil || stored.PushedAt == nil {
		t.Fatal("pushed_at harus terisi setelah push berhasil")
	}
}

func TestReceiveIsIdempotent(t *testing.T) {
	svc, repo, _ := newTestService()

	first, _, err := svc.Receive(context.Background(), sampleWebhook(), "")
	if err != nil {
		t.Fatalf("Receive() pertama error: %v", err)
	}

	second, duplicate, err := svc.Receive(context.Background(), sampleWebhook(), "")
	if err != nil {
		t.Fatalf("Receive() kedua error: %v", err)
	}
	if !duplicate {
		t.Fatal("event_id yang sama harus ditandai duplikat")
	}
	if second.ID != first.ID {
		t.Fatalf("id = %d, want %d (tidak boleh membuat baris baru)", second.ID, first.ID)
	}
	if len(repo.byID) != 1 {
		t.Fatalf("jumlah notifikasi tersimpan = %d, want 1", len(repo.byID))
	}
}

func TestReceiveUnknownRecipientReturnsValidation(t *testing.T) {
	svc, repo, _ := newTestService()

	req := sampleWebhook()
	req.Recipient = dto.WebhookRecipient{Username: "tidak-ada"}
	req.EventID = "leave:10:REJECTED:1"

	_, _, err := svc.Receive(context.Background(), req, "")
	var appErr *apperror.Error
	if !errors.As(err, &appErr) || appErr.Status != 422 {
		t.Fatalf("err = %v, want 422", err)
	}
	if len(repo.byID) != 0 {
		t.Fatalf("notifikasi tidak boleh tersimpan: %d", len(repo.byID))
	}
}

func TestReceiveWithoutEventIDReturnsValidation(t *testing.T) {
	svc, _, _ := newTestService()

	req := sampleWebhook()
	req.EventID = ""

	_, _, err := svc.Receive(context.Background(), req, "")
	var appErr *apperror.Error
	if !errors.As(err, &appErr) || appErr.Status != 422 {
		t.Fatalf("err = %v, want 422", err)
	}
}

func TestReceiveUsesIdempotencyHeader(t *testing.T) {
	svc, repo, _ := newTestService()

	req := sampleWebhook()
	req.EventID = ""

	response, _, err := svc.Receive(context.Background(), req, "header-event-1")
	if err != nil {
		t.Fatalf("Receive() error: %v", err)
	}
	if stored := repo.byID[response.ID]; stored == nil || stored.EventID != "header-event-1" {
		t.Fatalf("event_id = %v, want header-event-1", stored)
	}
}

func TestMarkReadAndUnreadCount(t *testing.T) {
	svc, _, _ := newTestService()

	first, _, _ := svc.Receive(context.Background(), sampleWebhook(), "")
	other := sampleWebhook()
	other.EventID = "leave:11:APPROVED:2"
	if _, _, err := svc.Receive(context.Background(), other, ""); err != nil {
		t.Fatalf("Receive() error: %v", err)
	}

	if count, _ := svc.UnreadCount(context.Background(), 7); count != 2 {
		t.Fatalf("unread = %d, want 2", count)
	}

	marked, err := svc.MarkRead(context.Background(), 7, first.ID)
	if err != nil {
		t.Fatalf("MarkRead() error: %v", err)
	}
	if !marked.Read {
		t.Fatal("notifikasi harus ditandai sudah dibaca")
	}
	if count, _ := svc.UnreadCount(context.Background(), 7); count != 1 {
		t.Fatalf("unread setelah mark read = %d, want 1", count)
	}

	if _, err := svc.MarkAllRead(context.Background(), 7); err != nil {
		t.Fatalf("MarkAllRead() error: %v", err)
	}
	if count, _ := svc.UnreadCount(context.Background(), 7); count != 0 {
		t.Fatalf("unread setelah mark all = %d, want 0", count)
	}
}

func TestReceiveRemovesUnregisteredToken(t *testing.T) {
	svc, repo, push := newTestService()

	if _, err := svc.RegisterDeviceToken(context.Background(), 7, dto.RegisterDeviceTokenRequest{Token: "stale-token"}); err != nil {
		t.Fatalf("RegisterDeviceToken() error: %v", err)
	}
	push.unregistered["stale-token"] = true

	if _, _, err := svc.Receive(context.Background(), sampleWebhook(), ""); err != nil {
		t.Fatalf("Receive() error: %v", err)
	}

	if _, exists := repo.tokens["stale-token"]; exists {
		t.Fatal("token unregistered harus dihapus dari DB")
	}
	if len(push.sent) != 0 {
		t.Fatalf("tidak boleh ada push terkirim, got %v", push.sent)
	}
}
