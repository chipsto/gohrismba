package dto

import (
	"strings"
	"unicode/utf8"

	"mbahris-api/internal/models"
)

// -----------------------------------------------------------------------------
// Request: Leaves (API_BLUEPRINT_GO.md §5.8)
// -----------------------------------------------------------------------------

// SubmitLeaveRequest adalah body `POST /api/v1/leaves` (multipart/form-data).
//
// Meniru StoreLeaveRequestRequest Laravel:
//   - leave_type_id : wajib, harus jenis cuti AKTIF (dicek di service)
//   - start_date    : wajib, format Y-m-d, tidak boleh sebelum hari ini
//   - end_date      : wajib, format Y-m-d, >= start_date
//   - reason        : wajib, 5..1000 karakter
//   - attachment    : opsional (validasi mime & ukuran dilakukan di service)
//   - delegate_to_user_id : opsional, harus user yang ada
type SubmitLeaveRequest struct {
	LeaveTypeID      uint64 `form:"leave_type_id" validate:"required,gt=0"`
	StartDate        string `form:"start_date" validate:"required,datetime=2006-01-02"`
	EndDate          string `form:"end_date" validate:"required,datetime=2006-01-02"`
	Reason           string `form:"reason" validate:"required,min=5,max=1000"`
	DelegateToUserID uint64 `form:"delegate_to_user_id" validate:"omitempty,gt=0"`
}

// BalanceQuery adalah query `GET /api/v1/leaves/balance`.
type BalanceQuery struct {
	Year int `form:"year"`
}

// MyLeavesQuery adalah query `GET /api/v1/leaves`.
type MyLeavesQuery struct {
	Status  string `form:"status"`
	Year    int    `form:"year"`
	Page    int    `form:"page"`
	PerPage int    `form:"per_page"`
}

// ApprovalsQuery adalah query `GET /api/v1/leaves/approvals`.
type ApprovalsQuery struct {
	Status  string `form:"status"`
	Search  string `form:"search"`
	Page    int    `form:"page"`
	PerPage int    `form:"per_page"`
}

// AllLeavesQuery adalah query `GET /api/v1/leaves/all` (Super Admin & Admin).
type AllLeavesQuery struct {
	Search    string `form:"search"`
	Status    string `form:"status"`
	Division  string `form:"division"`
	LeaveType string `form:"leave_type"`
	Year      string `form:"year"`
	From      string `form:"from"`
	To        string `form:"to"`
	Page      int    `form:"page"`
	PerPage   int    `form:"per_page"`
}

// DecideLeaveRequest adalah nilai tervalidasi body
// `PATCH /api/v1/leaves/{id}/decide`.
type DecideLeaveRequest struct {
	Status string
	Notes  string
}

// NewDecideLeaveRequest menormalkan & memvalidasi keputusan approval, meniru
// DecideLeaveRequestRequest Laravel (alias `action`, uppercase, notes ≥ 5 saat REJECTED).
//
// Mengembalikan map error per-field (kosong bila valid).
func NewDecideLeaveRequest(status, action, notes string) (*DecideLeaveRequest, map[string][]string) {
	normalized := strings.ToUpper(strings.TrimSpace(status))
	if normalized == "" {
		// `action` adalah alias `status` (prepareForValidation Laravel).
		normalized = strings.ToUpper(strings.TrimSpace(action))
	}

	trimmedNotes := strings.TrimSpace(notes)
	errors := map[string][]string{}

	if normalized != models.LeaveRequestStatusApproved && normalized != models.LeaveRequestStatusRejected {
		errors["status"] = []string{"keputusan harus salah satu dari: APPROVED, REJECTED."}
	}
	if utf8.RuneCountInString(trimmedNotes) > 1000 {
		errors["notes"] = []string{"notes maksimal 1000 karakter."}
	}
	if normalized == models.LeaveRequestStatusRejected && utf8.RuneCountInString(trimmedNotes) < 5 {
		errors["notes"] = []string{"Alasan penolakan wajib diisi minimal 5 karakter."}
	}
	if len(errors) > 0 {
		return nil, errors
	}

	return &DecideLeaveRequest{Status: normalized, Notes: trimmedNotes}, nil
}

// NormalizeLeaveStatus mengembalikan status pengajuan UPPERCASE yang dikenal,
// atau string kosong bila tidak dikenal (meniru
// LeaveRequestStatus::tryFrom(Str::upper($status))?->value).
func NormalizeLeaveStatus(status string) string {
	switch strings.ToUpper(strings.TrimSpace(status)) {
	case models.LeaveRequestStatusPending:
		return models.LeaveRequestStatusPending
	case models.LeaveRequestStatusApproved:
		return models.LeaveRequestStatusApproved
	case models.LeaveRequestStatusRejected:
		return models.LeaveRequestStatusRejected
	case models.LeaveRequestStatusCancelled:
		return models.LeaveRequestStatusCancelled
	default:
		return ""
	}
}
