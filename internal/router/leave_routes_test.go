package router_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"mbahris-api/internal/config"
	"mbahris-api/internal/dto"
	"mbahris-api/internal/handler"
	"mbahris-api/internal/models"
	"mbahris-api/internal/router"
	"mbahris-api/internal/service/leave"
	"mbahris-api/pkg/apperror"
	"mbahris-api/pkg/jwt"
)

// fakeLeaveService adalah implementasi leave.LeaveService untuk pengujian endpoint.
type fakeLeaveService struct {
	typesErr      error
	balanceErr    error
	colleaguesErr error
	mineErr       error
	submitErr     error
	detailErr     error
	approvalsErr  error
	decideErr     error
	allErr        error

	lastSubmitUserID uint64
	lastSubmit       dto.SubmitLeaveRequest
	lastSubmitFile   string
	lastDetailUserID uint64
	lastDetailID     uint64
	lastApproverID   uint64
	lastDecideID     uint64
	lastDecision     string
	lastNotes        string
	lastAllViewerID  uint64
	lastAllQuery     dto.AllLeavesQuery
}

var _ leave.LeaveService = (*fakeLeaveService)(nil)

func (f *fakeLeaveService) Types(_ context.Context) ([]dto.LeaveTypeResponse, error) {
	if f.typesErr != nil {
		return nil, f.typesErr
	}
	maxDays := uint16(12)
	return []dto.LeaveTypeResponse{{
		ID: 1, Name: "Cuti Tahunan", Code: "ANNUAL", MaxDaysPerRequest: &maxDays,
	}}, nil
}

func (f *fakeLeaveService) Balance(_ context.Context, userID uint64, year int) (*dto.LeaveBalanceResponse, error) {
	if f.balanceErr != nil {
		return nil, f.balanceErr
	}
	if year <= 0 {
		year = 2026
	}
	return &dto.LeaveBalanceResponse{
		Year: year, TotalQuota: 12, UsedQuota: 0, RemainingQuota: 12, UsagePercentage: 0,
	}, nil
}

func (f *fakeLeaveService) Colleagues(_ context.Context, _ uint64) ([]dto.ColleagueResponse, error) {
	if f.colleaguesErr != nil {
		return nil, f.colleaguesErr
	}
	return []dto.ColleagueResponse{{ID: 9, Name: "Rekan Kerja"}}, nil
}

func (f *fakeLeaveService) Mine(_ context.Context, userID uint64, _ dto.MyLeavesQuery) ([]dto.LeaveRequestResponse, int64, error) {
	if f.mineErr != nil {
		return nil, 0, f.mineErr
	}
	return []dto.LeaveRequestResponse{sampleLeaveResponse(userID)}, 1, nil
}

func (f *fakeLeaveService) Submit(_ context.Context, requesterID uint64, req dto.SubmitLeaveRequest, attachment *multipart.FileHeader) (*dto.LeaveRequestResponse, error) {
	f.lastSubmitUserID = requesterID
	f.lastSubmit = req
	if attachment != nil {
		f.lastSubmitFile = attachment.Filename
	}
	if f.submitErr != nil {
		return nil, f.submitErr
	}
	return &dto.LeaveRequestResponse{
		ID:              10,
		Status:          dto.LeaveStatusResponse{Value: models.LeaveRequestStatusPending, Label: "Menunggu Persetujuan"},
		StartDate:       strPtr("2026-12-01"),
		EndDate:         strPtr("2026-12-02"),
		TotalDays:       2,
		CanDecide:       false,
		CurrentApprover: &dto.LeaveUserBrief{ID: 5, Name: "Manager IT"},
	}, nil
}

func (f *fakeLeaveService) Detail(_ context.Context, viewerID uint64, id uint64) (*dto.LeaveDetailResponse, error) {
	f.lastDetailUserID = viewerID
	f.lastDetailID = id
	if f.detailErr != nil {
		return nil, f.detailErr
	}
	return &dto.LeaveDetailResponse{
		LeaveRequestResponse: sampleLeaveResponse(viewerID),
		ReviewContext:        nil,
	}, nil
}

func (f *fakeLeaveService) Approvals(_ context.Context, approverID uint64, _ dto.ApprovalsQuery) ([]dto.LeaveRequestResponse, int64, error) {
	f.lastApproverID = approverID
	if f.approvalsErr != nil {
		return nil, 0, f.approvalsErr
	}
	return []dto.LeaveRequestResponse{sampleLeaveResponse(99)}, 1, nil
}

func (f *fakeLeaveService) Decide(_ context.Context, approverID uint64, id uint64, decision string, notes string) (*dto.LeaveRequestResponse, error) {
	f.lastApproverID = approverID
	f.lastDecideID = id
	f.lastDecision = decision
	f.lastNotes = notes
	if f.decideErr != nil {
		return nil, f.decideErr
	}
	return &dto.LeaveRequestResponse{
		ID:     id,
		Status: dto.LeaveStatusResponse{Value: models.LeaveRequestStatusApproved, Label: "Disetujui"},
	}, nil
}

func (f *fakeLeaveService) All(_ context.Context, viewerID uint64, query dto.AllLeavesQuery) ([]dto.LeaveRequestResponse, int64, error) {
	f.lastAllViewerID = viewerID
	f.lastAllQuery = query
	if f.allErr != nil {
		return nil, 0, f.allErr
	}
	return []dto.LeaveRequestResponse{sampleLeaveResponse(7)}, 1, nil
}

func sampleLeaveResponse(userID uint64) dto.LeaveRequestResponse {
	return dto.LeaveRequestResponse{
		ID:        1,
		Status:    dto.LeaveStatusResponse{Value: models.LeaveRequestStatusPending, Label: "Menunggu Persetujuan"},
		StartDate: strPtr("2026-12-01"),
		EndDate:   strPtr("2026-12-02"),
		TotalDays: 2,
		Requester: &dto.LeaveRequesterResponse{ID: userID, Name: "Pemohon"},
		Histories: []dto.ApprovalHistoryResponse{},
	}
}

func strPtr(value string) *string { return &value }

// newLeaveTestEngine membangun engine dengan LeaveService palsu.
func newLeaveTestEngine(t *testing.T, fake *fakeLeaveService) (*gin.Engine, *jwt.Manager) {
	t.Helper()

	cfg := &config.Config{
		App:    config.AppConfig{Name: "MBA HRIS API (test)", Env: "test", Debug: false, Version: "test"},
		Server: config.ServerConfig{Host: "127.0.0.1", Port: "0"},
		CORS:   config.CORSConfig{AllowedOrigins: []string{"*"}},
		JWT: config.JWTConfig{
			Secret:     testJWTSecret,
			Issuer:     "mbahris-api-test",
			AccessTTL:  15 * time.Minute,
			RefreshTTL: time.Hour,
		},
	}

	manager := jwt.NewManager(cfg.JWT.Secret, cfg.JWT.Issuer, cfg.JWT.AccessTTL, cfg.JWT.RefreshTTL)

	engine := router.New(router.Dependencies{
		Config: cfg,
		Health: handler.NewHealthHandler(nil, cfg),
		Auth:   handler.NewAuthHandler(&fakeAuthService{}),
		Leave:  handler.NewLeaveHandler(fake),
		JWT:    manager,
	})

	return engine, manager
}

// multipartRequest membangun request multipart/form-data untuk POST /leaves.
func multipartRequest(t *testing.T, fields map[string]string, filename, content string) *http.Request {
	t.Helper()

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)

	for key, value := range fields {
		if err := writer.WriteField(key, value); err != nil {
			t.Fatalf("WriteField(%s) error: %v", key, err)
		}
	}

	if filename != "" {
		part, err := writer.CreateFormFile("attachment", filename)
		if err != nil {
			t.Fatalf("CreateFormFile() error: %v", err)
		}
		if _, err := part.Write([]byte(content)); err != nil {
			t.Fatalf("menulis isi lampiran error: %v", err)
		}
	}

	if err := writer.Close(); err != nil {
		t.Fatalf("writer.Close() error: %v", err)
	}

	request := httptest.NewRequest(http.MethodPost, "/api/v1/leaves", body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	return request
}

// doMultipart menjalankan request multipart dengan Bearer token.
func doMultipart(engine *gin.Engine, request *http.Request, token string) *httptest.ResponseRecorder {
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, request)
	return recorder
}

// -----------------------------------------------------------------------------
// Happy path: status + struktur JSON tiap endpoint
// -----------------------------------------------------------------------------

// rawEnvelope dipakai untuk endpoint yang `data`-nya bisa berupa array maupun object.
type rawEnvelope struct {
	Status    string              `json:"status"`
	Message   string              `json:"message"`
	Data      json.RawMessage     `json:"data"`
	Meta      json.RawMessage     `json:"meta"`
	Errors    map[string][]string `json:"errors"`
	ErrorCode string              `json:"error_code"`
}

func decodeRawEnvelope(t *testing.T, w *httptest.ResponseRecorder) rawEnvelope {
	t.Helper()
	var env rawEnvelope
	if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
		t.Fatalf("gagal decode envelope: %v (body: %s)", err, w.Body.String())
	}
	return env
}

// paginationMeta memvalidasi struktur meta pagination.
type paginationMeta struct {
	Page     int   `json:"page"`
	PerPage  int   `json:"per_page"`
	Total    int64 `json:"total"`
	LastPage int   `json:"last_page"`
}

func TestLeaveEndpointsHappyPath(t *testing.T) {
	cases := []struct {
		name      string
		method    string
		path      string
		body      string
		role      string
		wantArray bool
		wantMeta  bool
	}{
		{"types", http.MethodGet, "/api/v1/leaves/types", "", "staff", true, false},
		{"balance", http.MethodGet, "/api/v1/leaves/balance", "", "staff", false, false},
		{"colleagues", http.MethodGet, "/api/v1/leaves/colleagues", "", "staff", true, false},
		{"riwayat sendiri", http.MethodGet, "/api/v1/leaves", "", "staff", true, true},
		{"detail", http.MethodGet, "/api/v1/leaves/1", "", "staff", false, false},
		{"approvals", http.MethodGet, "/api/v1/leaves/approvals", "", "manager", true, true},
		{"all (admin)", http.MethodGet, "/api/v1/leaves/all", "", "super-admin", true, true},
		{"decide (approve)", http.MethodPatch, "/api/v1/leaves/1/decide", `{"status":"approved"}`, "manager", false, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeLeaveService{}
			engine, manager := newLeaveTestEngine(t, fake)
			token := accessToken(t, manager, testUserID, tc.role)

			w := doRequest(engine, tc.method, tc.path, tc.body, token)
			if w.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200 (body: %s)", w.Code, w.Body.String())
			}
			if ct := w.Header().Get("Content-Type"); ct == "" {
				t.Fatal("Content-Type harus application/json")
			}

			env := decodeRawEnvelope(t, w)
			if env.Status != "success" {
				t.Fatalf("envelope.status = %q, want success (body: %s)", env.Status, w.Body.String())
			}
			if env.Message == "" {
				t.Fatal("envelope.message tidak boleh kosong")
			}
			if len(env.Data) == 0 || string(env.Data) == "null" {
				t.Fatalf("envelope.data harus terisi, got %s", env.Data)
			}
			if tc.wantArray && env.Data[0] != '[' {
				t.Fatalf("data harus berupa array, got %s", env.Data)
			}
			if !tc.wantArray && env.Data[0] != '{' {
				t.Fatalf("data harus berupa object, got %s", env.Data)
			}

			if tc.wantMeta {
				var meta paginationMeta
				if err := json.Unmarshal(env.Meta, &meta); err != nil {
					t.Fatalf("meta pagination tidak valid: %v (%s)", err, env.Meta)
				}
				if meta.Page < 1 || meta.PerPage < 1 || meta.Total < 0 || meta.LastPage < 1 {
					t.Fatalf("meta pagination tidak wajar: %+v", meta)
				}
			} else if len(env.Meta) > 0 {
				t.Fatalf("meta tidak diharapkan pada endpoint ini: %s", env.Meta)
			}
		})
	}
}

func TestLeaveSubmitMultipart(t *testing.T) {
	fake := &fakeLeaveService{}
	engine, manager := newLeaveTestEngine(t, fake)
	token := accessToken(t, manager, testUserID, "staff")

	fields := map[string]string{
		"leave_type_id": "1",
		"start_date":    "2026-12-01",
		"end_date":      "2026-12-02",
		"reason":        "Acara keluarga di luar kota.",
	}
	request := multipartRequest(t, fields, "surat.pdf", "%PDF-1.4 dummy")

	w := doMultipart(engine, request, token)
	if w.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201 (body: %s)", w.Code, w.Body.String())
	}

	env := decodeRawEnvelope(t, w)
	if env.Status != "success" {
		t.Fatalf("envelope.status = %q, want success (body: %s)", env.Status, w.Body.String())
	}
	if fake.lastSubmitUserID != testUserID {
		t.Fatalf("user id diteruskan = %d, want %d", fake.lastSubmitUserID, testUserID)
	}
	if fake.lastSubmit.LeaveTypeID != 1 || fake.lastSubmit.Reason != fields["reason"] {
		t.Fatalf("payload submit tidak sesuai: %+v", fake.lastSubmit)
	}
	if fake.lastSubmitFile != "surat.pdf" {
		t.Fatalf("nama lampiran diteruskan = %q, want surat.pdf", fake.lastSubmitFile)
	}
}

// -----------------------------------------------------------------------------
// Proteksi middleware: token & role
// -----------------------------------------------------------------------------

func TestLeaveEndpointsRequireToken(t *testing.T) {
	cases := []struct{ method, path, body string }{
		{http.MethodGet, "/api/v1/leaves/types", ""},
		{http.MethodGet, "/api/v1/leaves/balance", ""},
		{http.MethodGet, "/api/v1/leaves/colleagues", ""},
		{http.MethodGet, "/api/v1/leaves", ""},
		{http.MethodPost, "/api/v1/leaves", ""},
		{http.MethodGet, "/api/v1/leaves/1", ""},
		{http.MethodGet, "/api/v1/leaves/approvals", ""},
		{http.MethodGet, "/api/v1/leaves/all", ""},
		{http.MethodPatch, "/api/v1/leaves/1/decide", `{"status":"approved"}`},
	}

	for _, tc := range cases {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			engine, _ := newLeaveTestEngine(t, &fakeLeaveService{})

			w := doRequest(engine, tc.method, tc.path, tc.body, "")
			if w.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want 401 (body: %s)", w.Code, w.Body.String())
			}

			env := decodeRawEnvelope(t, w)
			if env.Status != "error" || env.ErrorCode != "UNAUTHENTICATED" {
				t.Fatalf("envelope = %+v, want error/UNAUTHENTICATED", env)
			}
		})
	}
}

func TestLeaveRoleGates(t *testing.T) {
	cases := []struct {
		name   string
		method string
		path   string
		body   string
		role   string
	}{
		{"approvals menolak staff", http.MethodGet, "/api/v1/leaves/approvals", "", "staff"},
		{"all menolak manager", http.MethodGet, "/api/v1/leaves/all", "", "manager"},
		{"decide menolak staff", http.MethodPatch, "/api/v1/leaves/1/decide", `{"status":"approved"}`, "staff"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			engine, manager := newLeaveTestEngine(t, &fakeLeaveService{})
			token := accessToken(t, manager, testUserID, tc.role)

			w := doRequest(engine, tc.method, tc.path, tc.body, token)
			if w.Code != http.StatusForbidden {
				t.Fatalf("status = %d, want 403 (body: %s)", w.Code, w.Body.String())
			}

			env := decodeRawEnvelope(t, w)
			if env.ErrorCode != "FORBIDDEN" {
				t.Fatalf("error_code = %q, want FORBIDDEN", env.ErrorCode)
			}
		})
	}
}

func TestLeaveApprovalsAllowedForViewerRoles(t *testing.T) {
	roles := []string{"manager", "general-manager", "general-manager-hc", "direktur", "admin", "super-admin"}

	for _, role := range roles {
		t.Run(role, func(t *testing.T) {
			engine, manager := newLeaveTestEngine(t, &fakeLeaveService{})
			token := accessToken(t, manager, testUserID, role)

			w := doRequest(engine, http.MethodGet, "/api/v1/leaves/approvals", "", token)
			if w.Code != http.StatusOK {
				t.Fatalf("role %s harus diizinkan, got %d (body: %s)", role, w.Code, w.Body.String())
			}
		})
	}
}

func TestLeaveAllAllowedForUserManagers(t *testing.T) {
	for _, role := range []string{"super-admin", "admin"} {
		t.Run(role, func(t *testing.T) {
			engine, manager := newLeaveTestEngine(t, &fakeLeaveService{})
			token := accessToken(t, manager, testUserID, role)

			w := doRequest(engine, http.MethodGet, "/api/v1/leaves/all", "", token)
			if w.Code != http.StatusOK {
				t.Fatalf("role %s harus diizinkan, got %d (body: %s)", role, w.Code, w.Body.String())
			}
		})
	}
}

// -----------------------------------------------------------------------------
// Validasi input
// -----------------------------------------------------------------------------

func TestLeaveSubmitValidationErrors(t *testing.T) {
	engine, manager := newLeaveTestEngine(t, &fakeLeaveService{})
	token := accessToken(t, manager, testUserID, "staff")

	// leave_type_id & tanggal kosong, reason terlalu pendek.
	request := multipartRequest(t, map[string]string{"reason": "abc"}, "", "")

	w := doMultipart(engine, request, token)
	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422 (body: %s)", w.Code, w.Body.String())
	}

	env := decodeRawEnvelope(t, w)
	if env.ErrorCode != "VALIDATION_ERROR" {
		t.Fatalf("error_code = %q, want VALIDATION_ERROR", env.ErrorCode)
	}
	for _, field := range []string{"leave_type_id", "start_date", "end_date", "reason"} {
		if _, ok := env.Errors[field]; !ok {
			t.Fatalf("errors harus memuat %q, got %v", field, env.Errors)
		}
	}
}

func TestLeaveDecideValidationErrors(t *testing.T) {
	cases := []struct {
		name      string
		body      string
		wantField string
	}{
		{"status tidak dikenal", `{"status":"MAYBE"}`, "status"},
		{"status kosong", `{}`, "status"},
		{"reject tanpa alasan", `{"status":"rejected"}`, "notes"},
		{"reject alasan terlalu pendek", `{"status":"rejected","notes":"no"}`, "notes"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			engine, manager := newLeaveTestEngine(t, &fakeLeaveService{})
			token := accessToken(t, manager, testUserID, "manager")

			w := doRequest(engine, http.MethodPatch, "/api/v1/leaves/1/decide", tc.body, token)
			if w.Code != http.StatusUnprocessableEntity {
				t.Fatalf("status = %d, want 422 (body: %s)", w.Code, w.Body.String())
			}

			env := decodeRawEnvelope(t, w)
			if _, ok := env.Errors[tc.wantField]; !ok {
				t.Fatalf("errors harus memuat %q, got %v", tc.wantField, env.Errors)
			}
		})
	}
}

func TestLeaveDecideAcceptsActionAliasAndUppercase(t *testing.T) {
	fake := &fakeLeaveService{}
	engine, manager := newLeaveTestEngine(t, fake)
	token := accessToken(t, manager, testUserID, "manager")

	body := `{"action":"rejected","notes":"Beban kerja sedang tinggi."}`
	w := doRequest(engine, http.MethodPatch, "/api/v1/leaves/9/decide", body, token)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body: %s)", w.Code, w.Body.String())
	}
	if fake.lastDecision != models.LeaveRequestStatusRejected {
		t.Fatalf("keputusan diteruskan = %q, want REJECTED", fake.lastDecision)
	}
	if fake.lastNotes != "Beban kerja sedang tinggi." {
		t.Fatalf("notes diteruskan = %q", fake.lastNotes)
	}
	if fake.lastDecideID != 9 {
		t.Fatalf("id diteruskan = %d, want 9", fake.lastDecideID)
	}
}

// -----------------------------------------------------------------------------
// Pemetaan error service -> envelope
// -----------------------------------------------------------------------------

func TestLeaveServiceErrorsAreMappedToEnvelope(t *testing.T) {
	cases := []struct {
		name       string
		fake       *fakeLeaveService
		method     string
		path       string
		body       string
		role       string
		wantStatus int
		wantCode   string
		wantErrors bool
	}{
		{
			"kuota tidak mencukupi",
			&fakeLeaveService{balanceErr: apperror.Unprocessable(apperror.CodeInsufficientLeaveBalance, "Sisa kuota tidak mencukupi.")},
			http.MethodGet, "/api/v1/leaves/balance", "", "staff", 422, "INSUFFICIENT_LEAVE_BALANCE", false,
		},
		{
			"periode tidak valid",
			&fakeLeaveService{mineErr: apperror.Unprocessable(apperror.CodeLeavePeriodInvalid, "Periode tidak valid.")},
			http.MethodGet, "/api/v1/leaves", "", "staff", 422, "LEAVE_PERIOD_INVALID", false,
		},
		{
			"rantai approval tidak tersedia",
			&fakeLeaveService{colleaguesErr: apperror.Unprocessable(apperror.CodeApprovalChainUnavailable, "Belum ada atasan.")},
			http.MethodGet, "/api/v1/leaves/colleagues", "", "staff", 422, "APPROVAL_CHAIN_UNAVAILABLE", false,
		},
		{
			"pengajuan sudah diputuskan",
			&fakeLeaveService{decideErr: apperror.Conflict(apperror.CodeLeaveAlreadyDecided, "Sudah diproses.")},
			http.MethodPatch, "/api/v1/leaves/1/decide", `{"status":"approved"}`, "manager", 409, "LEAVE_ALREADY_DECIDED", false,
		},
		{
			"bukan approver tahap ini",
			&fakeLeaveService{decideErr: apperror.Forbidden("Bukan approver.").WithCode(apperror.CodeUnauthorizedLeaveApproval)},
			http.MethodPatch, "/api/v1/leaves/1/decide", `{"status":"approved"}`, "manager", 403, "UNAUTHORIZED_LEAVE_APPROVAL", false,
		},
		{
			"tidak ditemukan",
			&fakeLeaveService{detailErr: apperror.NotFound("Pengajuan cuti tidak ditemukan.")},
			http.MethodGet, "/api/v1/leaves/99", "", "staff", 404, "NOT_FOUND", false,
		},
		{
			"validasi dari service",
			&fakeLeaveService{mineErr: apperror.Validation(map[string][]string{"end_date": {"Rentang tidak memuat hari kerja."}})},
			http.MethodGet, "/api/v1/leaves", "", "staff", 422, "VALIDATION_ERROR", true,
		},
		{
			"error tak terduga",
			&fakeLeaveService{typesErr: errors.New("koneksi database terputus")},
			http.MethodGet, "/api/v1/leaves/types", "", "staff", 500, "INTERNAL_SERVER_ERROR", false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			engine, manager := newLeaveTestEngine(t, tc.fake)
			token := accessToken(t, manager, testUserID, tc.role)

			w := doRequest(engine, tc.method, tc.path, tc.body, token)
			if w.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d (body: %s)", w.Code, tc.wantStatus, w.Body.String())
			}

			env := decodeRawEnvelope(t, w)
			if env.Status != "error" {
				t.Fatalf("envelope.status = %q, want error", env.Status)
			}
			if env.ErrorCode != tc.wantCode {
				t.Fatalf("error_code = %q, want %q", env.ErrorCode, tc.wantCode)
			}
			if tc.wantErrors && len(env.Errors) == 0 {
				t.Fatal("errors harus terisi untuk error validasi")
			}
		})
	}
}

func TestLeaveStaticRoutesNotCapturedByIDParam(t *testing.T) {
	// Memastikan urutan registrasi rute benar: path statis tidak tertangkap "/:id".
	engine, manager := newLeaveTestEngine(t, &fakeLeaveService{})
	token := accessToken(t, manager, testUserID, "super-admin")

	for _, path := range []string{
		"/api/v1/leaves/types",
		"/api/v1/leaves/balance",
		"/api/v1/leaves/colleagues",
		"/api/v1/leaves/approvals",
		"/api/v1/leaves/all",
	} {
		w := doRequest(engine, http.MethodGet, path, "", token)
		if w.Code != http.StatusOK {
			t.Fatalf("%s harus 200 (tidak tertangkap /:id), got %d (body: %s)", path, w.Code, w.Body.String())
		}
	}

	// id non-numerik -> 404 (setara route model binding Laravel).
	notFound := doRequest(engine, http.MethodGet, "/api/v1/leaves/abc", "", token)
	if notFound.Code != http.StatusNotFound {
		t.Fatalf("id non-numerik harus 404, got %d", notFound.Code)
	}
}
