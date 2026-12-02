package dto

import (
	"time"

	"mbahris-api/internal/config"
	"mbahris-api/internal/models"
)

// -----------------------------------------------------------------------------
// Response: Leaves
// -----------------------------------------------------------------------------

// LeaveTypeResponse adalah item `GET /api/v1/leaves/types`.
type LeaveTypeResponse struct {
	ID                  uint64  `json:"id"`
	Name                string  `json:"name"`
	Code                string  `json:"code"`
	Category            *string `json:"category"`
	CategoryLabel       string  `json:"category_label"`
	Description         *string `json:"description"`
	MaxDaysPerRequest   *uint16 `json:"max_days_per_request"`
	RequiresAttachment  bool    `json:"requires_attachment"`
	ConsumesAnnualQuota bool    `json:"consumes_annual_quota"`
}

// NewLeaveTypeResponse memetakan model LeaveType ke DTO.
func NewLeaveTypeResponse(leaveType models.LeaveType) LeaveTypeResponse {
	response := LeaveTypeResponse{
		ID:                  leaveType.ID,
		Name:                leaveType.Name,
		Code:                leaveType.Code,
		Category:            leaveType.Category,
		Description:         leaveType.Description,
		MaxDaysPerRequest:   leaveType.MaxDaysPerRequest,
		RequiresAttachment:  leaveType.RequiresAttachment,
		ConsumesAnnualQuota: leaveType.ConsumesAnnualQuota,
	}
	if leaveType.Category != nil {
		response.CategoryLabel = models.LeaveTypeCategoryLabel(*leaveType.Category)
	}
	return response
}

// LeaveBalanceResponse adalah data `GET /api/v1/leaves/balance`
// (meniru LeaveBalanceResource).
type LeaveBalanceResponse struct {
	Year            int `json:"year"`
	TotalQuota      int `json:"total_quota"`
	UsedQuota       int `json:"used_quota"`
	RemainingQuota  int `json:"remaining_quota"`
	UsagePercentage int `json:"usage_percentage"`
}

// NewLeaveBalanceResponse memetakan model LeaveBalance ke DTO.
func NewLeaveBalanceResponse(balance models.LeaveBalance) LeaveBalanceResponse {
	return LeaveBalanceResponse{
		Year:            int(balance.Year),
		TotalQuota:      int(balance.TotalQuota),
		UsedQuota:       int(balance.UsedQuota),
		RemainingQuota:  int(balance.RemainingQuota),
		UsagePercentage: balance.UsagePercentage(),
	}
}

// ColleagueResponse adalah item `GET /api/v1/leaves/colleagues`.
type ColleagueResponse struct {
	ID       uint64  `json:"id"`
	Name     string  `json:"name"`
	Position *string `json:"position"`
}

// LeaveStatusResponse menampilkan status sebagai value + label.
type LeaveStatusResponse struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// LeaveRequesterResponse adalah ringkasan pemohon.
type LeaveRequesterResponse struct {
	ID        uint64  `json:"id"`
	Name      string  `json:"name"`
	Email     *string `json:"email"`
	Position  *string `json:"position"`
	Placement string  `json:"placement"`
}

// LeaveTypeBrief adalah ringkasan jenis cuti.
type LeaveTypeBrief struct {
	ID   uint64 `json:"id"`
	Name string `json:"name"`
	Code string `json:"code"`
}

// LeaveUserBrief adalah ringkasan user (approver / pengganti tugas).
type LeaveUserBrief struct {
	ID       uint64  `json:"id"`
	Name     string  `json:"name"`
	Position *string `json:"position"`
}

// LeaveProgressResponse menampilkan kemajuan approval.
type LeaveProgressResponse struct {
	CurrentStep uint8 `json:"current_step"`
	TotalSteps  uint8 `json:"total_steps"`
}

// LeaveHistoryActor adalah pelaku pada riwayat approval.
type LeaveHistoryActor struct {
	ID   uint64 `json:"id"`
	Name string `json:"name"`
}

// ApprovalHistoryResponse adalah item riwayat approval
// (meniru ApprovalHistoryResource).
type ApprovalHistoryResponse struct {
	ID       uint64              `json:"id"`
	Status   LeaveStatusResponse `json:"status"`
	Notes    *string             `json:"notes"`
	Actor    *LeaveHistoryActor  `json:"actor"`
	ActionAt *string             `json:"action_at"`
}

// LeaveRequestResponse adalah representasi pengajuan cuti
// (meniru LeaveRequestResource).
type LeaveRequestResponse struct {
	ID              uint64                    `json:"id"`
	Status          LeaveStatusResponse       `json:"status"`
	Requester       *LeaveRequesterResponse   `json:"requester"`
	LeaveType       *LeaveTypeBrief           `json:"leave_type"`
	StartDate       *string                   `json:"start_date"`
	EndDate         *string                   `json:"end_date"`
	PeriodLabel     string                    `json:"period_label"`
	TotalDays       int                       `json:"total_days"`
	Reason          string                    `json:"reason"`
	AttachmentURL   *string                   `json:"attachment_url"`
	DelegateTo      *LeaveUserBrief           `json:"delegate_to"`
	CurrentApprover *LeaveUserBrief           `json:"current_approver"`
	Progress        LeaveProgressResponse     `json:"progress"`
	Histories       []ApprovalHistoryResponse `json:"histories"`
	DecidedAt       *string                   `json:"decided_at"`
	SubmittedAt     *string                   `json:"submitted_at"`
	CanDecide       bool                      `json:"can_decide"`
}

// LeaveDetailResponse adalah `GET /api/v1/leaves/{id}`:
// pengajuan + review_context (diisi hanya bila sedang menunggu keputusan viewer).
type LeaveDetailResponse struct {
	LeaveRequestResponse
	ReviewContext *LeaveReviewContextResponse `json:"review_context"`
}

// LeaveReviewContextResponse adalah konteks tambahan untuk atasan.
type LeaveReviewContextResponse struct {
	RequesterBalance *LeaveBalanceResponse  `json:"requester_balance"`
	TeamConflicts    []TeamConflictResponse `json:"team_conflicts"`
}

// TeamConflictResponse adalah jadwal rekan yang bertabrakan.
type TeamConflictResponse struct {
	ID          uint64  `json:"id"`
	Employee    *string `json:"employee"`
	Position    *string `json:"position"`
	LeaveType   *string `json:"leave_type"`
	PeriodLabel string  `json:"period_label"`
	TotalDays   int     `json:"total_days"`
	Status      string  `json:"status"`
}

// datePtr memformat tanggal menjadi string Y-m-d.
func datePtr(t time.Time) *string {
	value := t.Format("2006-01-02")
	return &value
}

// isoPtr memformat waktu menjadi ISO-8601 (meniru toIso8601String()).
func isoPtr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	value := t.Format(time.RFC3339)
	return &value
}

// -----------------------------------------------------------------------------
// Builder
// -----------------------------------------------------------------------------

// NewColleagueResponse memetakan user rekan kerja ke DTO.
func NewColleagueResponse(user models.User) ColleagueResponse {
	return ColleagueResponse{ID: user.ID, Name: user.Name, Position: user.Position}
}

// NewLeaveRequestResponse memetakan pengajuan (beserta relasi yang sudah
// di-preload) ke DTO. viewerID dipakai untuk menghitung `can_decide`.
func NewLeaveRequestResponse(request *models.LeaveRequest, cfg config.HRISConfig, viewerID uint64) LeaveRequestResponse {
	response := LeaveRequestResponse{
		ID:          request.ID,
		Status:      LeaveStatusResponse{Value: request.Status, Label: request.StatusLabel()},
		StartDate:   datePtr(request.StartDate),
		EndDate:     datePtr(request.EndDate),
		PeriodLabel: request.PeriodLabel(),
		TotalDays:   int(request.TotalDays),
		Reason:      request.Reason,
		Progress: LeaveProgressResponse{
			CurrentStep: request.CurrentStep,
			TotalSteps:  request.TotalSteps,
		},
		Histories:   make([]ApprovalHistoryResponse, 0, len(request.ApprovalHistories)),
		DecidedAt:   isoPtr(request.DecidedAt),
		SubmittedAt: isoPtr(&request.CreatedAt),
		CanDecide:   viewerID != 0 && request.IsAwaitingDecision(viewerID),
	}

	if request.User != nil {
		response.Requester = &LeaveRequesterResponse{
			ID:        request.User.ID,
			Name:      request.User.Name,
			Email:     request.User.Email,
			Position:  request.User.Position,
			Placement: request.User.PlacementLabel(),
		}
	}

	if request.LeaveType != nil {
		response.LeaveType = &LeaveTypeBrief{
			ID:   request.LeaveType.ID,
			Name: request.LeaveType.Name,
			Code: request.LeaveType.Code,
		}
	}

	if request.AttachmentURL != nil && *request.AttachmentURL != "" {
		url := cfg.AttachmentURL(*request.AttachmentURL)
		response.AttachmentURL = &url
	}

	if request.DelegateToUser != nil {
		response.DelegateTo = &LeaveUserBrief{
			ID:       request.DelegateToUser.ID,
			Name:     request.DelegateToUser.Name,
			Position: request.DelegateToUser.Position,
		}
	}

	if request.CurrentApprover != nil {
		response.CurrentApprover = &LeaveUserBrief{
			ID:       request.CurrentApprover.ID,
			Name:     request.CurrentApprover.Name,
			Position: request.CurrentApprover.Position,
		}
	}

	for _, history := range request.ApprovalHistories {
		item := ApprovalHistoryResponse{
			ID:       history.ID,
			Status:   LeaveStatusResponse{Value: history.Status, Label: models.LeaveApprovalStatusLabel(history.Status)},
			Notes:    history.Notes,
			ActionAt: isoPtr(history.ActionAt),
		}
		if history.Approver != nil {
			item.Actor = &LeaveHistoryActor{ID: history.Approver.ID, Name: history.Approver.Name}
		}
		response.Histories = append(response.Histories, item)
	}

	return response
}

// NewLeaveDetailResponse membentuk DTO detail beserta review_context.
func NewLeaveDetailResponse(request *models.LeaveRequest, cfg config.HRISConfig, viewerID uint64, reviewContext *LeaveReviewContextResponse) LeaveDetailResponse {
	return LeaveDetailResponse{
		LeaveRequestResponse: NewLeaveRequestResponse(request, cfg, viewerID),
		ReviewContext:        reviewContext,
	}
}

// NewLeaveReviewContextResponse membentuk konteks review atasan
// (sisa kuota pemohon + jadwal tim yang bentrok).
func NewLeaveReviewContextResponse(balance *models.LeaveBalance, conflicts []models.LeaveRequest) *LeaveReviewContextResponse {
	context := &LeaveReviewContextResponse{TeamConflicts: make([]TeamConflictResponse, 0, len(conflicts))}

	if balance != nil {
		item := NewLeaveBalanceResponse(*balance)
		context.RequesterBalance = &item
	}

	for _, conflict := range conflicts {
		context.TeamConflicts = append(context.TeamConflicts, newTeamConflictResponse(conflict))
	}

	return context
}

func newTeamConflictResponse(conflict models.LeaveRequest) TeamConflictResponse {
	item := TeamConflictResponse{
		ID:          conflict.ID,
		PeriodLabel: conflict.PeriodLabel(),
		TotalDays:   int(conflict.TotalDays),
		Status:      conflict.Status,
	}

	if conflict.User != nil {
		item.Employee = &conflict.User.Name
		item.Position = conflict.User.Position
	}
	if conflict.LeaveType != nil {
		item.LeaveType = &conflict.LeaveType.Name
	}

	return item
}
