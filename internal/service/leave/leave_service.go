// Package leave menampung aturan bisnis modul cuti — replikasi app/Services/Leave/*.
package leave

import (
	"context"
	"errors"
	"fmt"
	"mime/multipart"
	"strconv"
	"strings"
	"time"

	"mbahris-api/internal/config"
	"mbahris-api/internal/dto"
	"mbahris-api/internal/models"
	"mbahris-api/internal/repository"
	"mbahris-api/pkg/apperror"
	"mbahris-api/pkg/pagination"
)

// Pesan error domain modul cuti (mengikuti App\Exceptions\Leave\*).
const (
	msgInvalidRange       = "Tanggal selesai tidak boleh mendahului tanggal mulai."
	msgNoWorkingDay       = "Rentang tanggal yang dipilih tidak memuat hari kerja (Sabtu & Minggu tidak dihitung)."
	msgOverlapping        = "Anda masih memiliki pengajuan cuti aktif pada rentang tanggal tersebut."
	msgNoApprover         = "Belum ada atasan yang dapat menyetujui pengajuan Anda. Hubungi Admin HRIS untuk melengkapi struktur organisasi."
	msgNotCurrentApprover = "Anda bukan approver yang berwenang untuk pengajuan ini pada tahap saat ini."
	msgLeaveNotFound      = "Pengajuan cuti tidak ditemukan."
	msgForbiddenView      = "Anda tidak berwenang melihat pengajuan cuti ini."
)

// LeaveService menampung aturan bisnis modul cuti (API_BLUEPRINT_GO.md §5.8).
type LeaveService interface {
	Types(ctx context.Context) ([]dto.LeaveTypeResponse, error)
	Balance(ctx context.Context, userID uint64, year int) (*dto.LeaveBalanceResponse, error)
	Colleagues(ctx context.Context, userID uint64) ([]dto.ColleagueResponse, error)
	Mine(ctx context.Context, userID uint64, query dto.MyLeavesQuery) ([]dto.LeaveRequestResponse, int64, error)

	Submit(ctx context.Context, requesterID uint64, req dto.SubmitLeaveRequest, attachment *multipart.FileHeader) (*dto.LeaveRequestResponse, error)
	Detail(ctx context.Context, viewerID uint64, id uint64) (*dto.LeaveDetailResponse, error)
	Approvals(ctx context.Context, approverID uint64, query dto.ApprovalsQuery) ([]dto.LeaveRequestResponse, int64, error)
	Decide(ctx context.Context, approverID uint64, id uint64, decision string, notes string) (*dto.LeaveRequestResponse, error)
	All(ctx context.Context, viewerID uint64, query dto.AllLeavesQuery) ([]dto.LeaveRequestResponse, int64, error)
}

type leaveService struct {
	leaves      repository.LeaveRepository
	staff       repository.StaffDirectoryRepository
	users       repository.UserRepository
	workingDays *WorkingDayCalculator
	chain       *ApprovalChain
	cfg         config.HRISConfig
}

// NewLeaveService membuat LeaveService.
func NewLeaveService(
	leaves repository.LeaveRepository,
	staff repository.StaffDirectoryRepository,
	users repository.UserRepository,
	cfg config.HRISConfig,
) LeaveService {
	return &leaveService{
		leaves:      leaves,
		staff:       staff,
		users:       users,
		workingDays: NewWorkingDayCalculator(),
		chain:       NewApprovalChain(staff),
		cfg:         cfg,
	}
}

// -----------------------------------------------------------------------------
// Jenis cuti, kuota, rekan kerja, riwayat sendiri
// -----------------------------------------------------------------------------

// Types mengembalikan jenis cuti yang aktif (scope active), diurutkan nama.
func (s *leaveService) Types(ctx context.Context) ([]dto.LeaveTypeResponse, error) {
	types, err := s.leaves.ActiveLeaveTypes(ctx)
	if err != nil {
		return nil, apperror.Internal(err)
	}

	items := make([]dto.LeaveTypeResponse, 0, len(types))
	for _, leaveType := range types {
		items = append(items, dto.NewLeaveTypeResponse(leaveType))
	}
	return items, nil
}

// Balance mengambil kuota cuti user pada tahun tertentu; dibuat otomatis dengan
// kuota default bila belum ada (meniru User::leaveBalance() Laravel).
func (s *leaveService) Balance(ctx context.Context, userID uint64, year int) (*dto.LeaveBalanceResponse, error) {
	if year <= 0 {
		year = time.Now().Year()
	}

	balance, err := s.leaves.FirstOrCreateBalance(ctx, userID, year, uint16(s.cfg.LeaveDefaultQuota))
	if err != nil {
		return nil, apperror.Internal(err)
	}

	response := dto.NewLeaveBalanceResponse(*balance)
	return &response, nil
}

// Colleagues mengembalikan rekan kerja untuk opsi pengganti tugas.
func (s *leaveService) Colleagues(ctx context.Context, userID uint64) ([]dto.ColleagueResponse, error) {
	user, _, err := s.loadUserContext(ctx, userID)
	if err != nil {
		return nil, err
	}

	colleagues, err := s.staff.ColleaguesOf(ctx, user)
	if err != nil {
		return nil, apperror.Internal(err)
	}

	items := make([]dto.ColleagueResponse, 0, len(colleagues))
	for _, colleague := range colleagues {
		items = append(items, dto.NewColleagueResponse(colleague))
	}
	return items, nil
}

// Mine mengembalikan riwayat pengajuan milik user (filter status/tahun + pagination).
func (s *leaveService) Mine(ctx context.Context, userID uint64, query dto.MyLeavesQuery) ([]dto.LeaveRequestResponse, int64, error) {
	params := pagination.New(query.Page, query.PerPage)

	filter := repository.LeaveFilter{
		UserID:               &userID,
		Status:               dto.NormalizeLeaveStatus(query.Status),
		OrderByCreatedAtDesc: true,
	}
	if query.Year > 0 {
		year := query.Year
		filter.Year = &year
	}

	return s.list(ctx, filter, params, userID)
}

// list menjalankan query daftar lalu memetakan hasilnya ke DTO.
func (s *leaveService) list(ctx context.Context, filter repository.LeaveFilter, params pagination.Params, viewerID uint64) ([]dto.LeaveRequestResponse, int64, error) {
	rows, total, err := s.leaves.ListRequests(ctx, filter, params)
	if err != nil {
		return nil, 0, apperror.Internal(err)
	}

	items := make([]dto.LeaveRequestResponse, 0, len(rows))
	for i := range rows {
		items = append(items, dto.NewLeaveRequestResponse(&rows[i], s.cfg, viewerID))
	}
	return items, total, nil
}

// loadUserContext memuat user beserta relasi organisasi dan daftar perannya.
func (s *leaveService) loadUserContext(ctx context.Context, userID uint64) (*models.User, []string, error) {
	user, err := s.users.FindByID(ctx, userID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, nil, apperror.NotFound("Pengguna tidak ditemukan.")
		}
		return nil, nil, apperror.Internal(err)
	}

	roles, err := s.users.RoleNames(ctx, userID)
	if err != nil {
		return nil, nil, apperror.Internal(err)
	}

	return user, roles, nil
}

// validationError membentuk error validasi 422 per-field.
func validationError(field string, messages ...string) error {
	return apperror.Validation(map[string][]string{field: messages})
}

// -----------------------------------------------------------------------------
// Pengajuan cuti (submit)
// -----------------------------------------------------------------------------

// Submit membuat pengajuan cuti baru (status PENDING, current_approver = atasan
// langsung) — replikasi LeaveRequestService::submit().
func (s *leaveService) Submit(ctx context.Context, requesterID uint64, req dto.SubmitLeaveRequest, attachment *multipart.FileHeader) (*dto.LeaveRequestResponse, error) {
	requester, roles, err := s.loadUserContext(ctx, requesterID)
	if err != nil {
		return nil, err
	}

	start, err := ParseDate(req.StartDate)
	if err != nil {
		return nil, validationError("start_date", "tanggal mulai harus berformat YYYY-MM-DD.")
	}
	end, err := ParseDate(req.EndDate)
	if err != nil {
		return nil, validationError("end_date", "tanggal selesai harus berformat YYYY-MM-DD.")
	}

	// end_date >= start_date (rule after_or_equal:start_date Laravel).
	if end.Before(start) {
		return nil, apperror.Unprocessable(apperror.CodeLeavePeriodInvalid, msgInvalidRange)
	}

	// start_date tidak boleh sebelum hari ini (rule after_or_equal:today Laravel).
	if start.Before(StartOfDay(time.Now())) {
		return nil, validationError("start_date", "tanggal mulai tidak boleh sebelum hari ini.")
	}

	// Hitung hari kerja (Sabtu & Minggu dikecualikan).
	totalDays := s.workingDays.Count(start, end)
	if totalDays < 1 {
		return nil, apperror.Unprocessable(apperror.CodeLeavePeriodInvalid, msgNoWorkingDay)
	}

	// Jenis cuti harus ada & aktif (Rule::exists(...)->where('is_active', true)).
	leaveType, err := s.leaves.FindLeaveType(ctx, req.LeaveTypeID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, validationError("leave_type_id", "jenis cuti yang dipilih tidak valid.")
		}
		return nil, apperror.Internal(err)
	}
	if !leaveType.IsActive {
		return nil, validationError("leave_type_id", "jenis cuti yang dipilih tidak valid.")
	}

	// Batas maksimal hari per pengajuan.
	if leaveType.MaxDaysPerRequest != nil && totalDays > int(*leaveType.MaxDaysPerRequest) {
		return nil, validationError("end_date", fmt.Sprintf(
			"Jenis cuti %s maksimal %d hari per pengajuan.", leaveType.Name, *leaveType.MaxDaysPerRequest))
	}

	// Jenis cuti tertentu mewajibkan lampiran.
	if leaveType.RequiresAttachment && attachment == nil {
		return nil, validationError("attachment", fmt.Sprintf(
			"Jenis cuti %s wajib melampirkan dokumen pendukung.", leaveType.Name))
	}

	// Validasi lampiran (mime & ukuran).
	if attachment != nil {
		if err := s.validateAttachment(attachment); err != nil {
			return nil, err
		}
	}

	// Pengganti tugas harus user yang terdaftar.
	if req.DelegateToUserID > 0 {
		exists, existsErr := s.staff.UserExists(ctx, req.DelegateToUserID)
		if existsErr != nil {
			return nil, apperror.Internal(existsErr)
		}
		if !exists {
			return nil, validationError("delegate_to_user_id", "pengganti tugas yang dipilih tidak valid.")
		}
	}

	// Tidak boleh tumpang tindih dengan pengajuan aktif (PENDING/APPROVED).
	overlapping, err := s.leaves.ExistsOverlapping(ctx, requester.ID, start, end)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	if overlapping {
		return nil, apperror.Unprocessable(apperror.CodeLeavePeriodInvalid, msgOverlapping)
	}

	// Sisa kuota diperiksa hanya untuk jenis cuti yang memotong kuota tahunan
	// (meniru LeaveRequestService::submit Laravel). Jenis cuti di luar kuota
	// tahunan (sakit, melahirkan, duka, dsb.) dilewati.
	if leaveType.ConsumesAnnualQuota {
		balance, err := s.leaves.FirstOrCreateBalance(ctx, requester.ID, start.Year(), uint16(s.cfg.LeaveDefaultQuota))
		if err != nil {
			return nil, apperror.Internal(err)
		}
		if totalDays > int(balance.RemainingQuota) {
			return nil, apperror.Unprocessable(apperror.CodeInsufficientLeaveBalance, fmt.Sprintf(
				"Sisa kuota cuti %s tidak mencukupi: tersisa %d hari, sedangkan pengajuan %d hari.",
				requester.Name, balance.RemainingQuota, totalDays))
		}
	}

	// Rantai approver.
	approvers, err := s.chain.ApproversFor(ctx, requester, roles)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	if len(approvers) == 0 {
		return nil, apperror.Unprocessable(apperror.CodeApprovalChainUnavailable, msgNoApprover)
	}

	return s.persistSubmission(ctx, requester, req, leaveType, start, end, totalDays, approvers, attachment)
}

// persistSubmission menyimpan pengajuan + riwayat SUBMITTED dalam satu transaksi,
// lalu memuat ulang relasi untuk response. Lampiran dihapus bila transaksi gagal.
func (s *leaveService) persistSubmission(
	ctx context.Context,
	requester *models.User,
	req dto.SubmitLeaveRequest,
	leaveType *models.LeaveType,
	start, end time.Time,
	totalDays int,
	approvers []models.User,
	attachment *multipart.FileHeader,
) (*dto.LeaveRequestResponse, error) {
	attachmentPath, err := s.storeAttachment(attachment)
	if err != nil {
		return nil, err
	}

	approverIDs := make([]uint64, 0, len(approvers))
	for _, approver := range approvers {
		approverIDs = append(approverIDs, approver.ID)
	}

	now := time.Now()
	var created *models.LeaveRequest

	err = s.leaves.Transaction(ctx, func(tx repository.LeaveRepository) error {
		request := &models.LeaveRequest{
			UserID:            requester.ID,
			LeaveTypeID:       leaveType.ID,
			StartDate:         start,
			EndDate:           end,
			TotalDays:         uint16(totalDays),
			Reason:            strings.TrimSpace(req.Reason),
			AttachmentURL:     stringPtr(attachmentPath),
			DelegateToUserID:  uint64Ptr(req.DelegateToUserID),
			Status:            models.LeaveRequestStatusPending,
			CurrentApproverID: &approvers[0].ID,
			ApproverIDsJSON:   models.ApproverIDsJSON(approverIDs),
			CurrentStep:       1,
			TotalSteps:        uint8(len(approvers)),
		}

		if createErr := tx.CreateRequest(ctx, request); createErr != nil {
			return createErr
		}

		history := &models.ApprovalHistory{
			LeaveRequestID: request.ID,
			ApproverID:     &requester.ID,
			Status:         models.LeaveApprovalStatusSubmitted,
			Notes:          stringPtr("Pengajuan cuti dikirim oleh pemohon."),
			ActionAt:       &now,
		}
		if historyErr := tx.CreateHistory(ctx, history); historyErr != nil {
			return historyErr
		}

		created = request
		return nil
	})
	if err != nil {
		s.removeAttachment(attachmentPath)
		return nil, apperror.Internal(err)
	}

	fresh, err := s.leaves.FindRequest(ctx, created.ID)
	if err != nil {
		return nil, apperror.Internal(err)
	}

	response := dto.NewLeaveRequestResponse(fresh, s.cfg, requester.ID)
	return &response, nil
}

// Detail mengambil satu pengajuan; atasan yang berwenang memutuskan mendapat
// tambahan `review_context` (sisa kuota pemohon + jadwal tim yang bentrok).
func (s *leaveService) Detail(ctx context.Context, viewerID uint64, id uint64) (*dto.LeaveDetailResponse, error) {
	viewer, roles, err := s.loadUserContext(ctx, viewerID)
	if err != nil {
		return nil, err
	}

	request, err := s.leaves.FindRequest(ctx, id)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, apperror.NotFound(msgLeaveNotFound)
		}
		return nil, apperror.Internal(err)
	}

	if !canViewLeaveRequest(viewer, roles, request) {
		return nil, apperror.Forbidden(msgForbiddenView)
	}

	var reviewContext *dto.LeaveReviewContextResponse
	if request.IsAwaitingDecision(viewer.ID) && request.User != nil {
		balance, balanceErr := s.leaves.BalanceForUser(ctx, request.UserID, request.StartDate.Year())
		if balanceErr != nil && !errors.Is(balanceErr, repository.ErrNotFound) {
			return nil, apperror.Internal(balanceErr)
		}

		conflicts, conflictsErr := s.leaves.TeamConflicts(ctx, request.User, request.StartDate, request.EndDate)
		if conflictsErr != nil {
			return nil, apperror.Internal(conflictsErr)
		}

		reviewContext = dto.NewLeaveReviewContextResponse(balance, conflicts)
	}

	response := dto.NewLeaveDetailResponse(request, s.cfg, viewer.ID, reviewContext)
	return &response, nil
}

// canViewLeaveRequest meniru LeaveRequestPolicy::view(): pemohon, approver pada
// rantai, atasan yang sedang menunggu keputusan, atau Super Admin/Admin.
func canViewLeaveRequest(viewer *models.User, viewerRoles []string, request *models.LeaveRequest) bool {
	if viewer == nil {
		return false
	}
	if viewer.ID == request.UserID || request.IsAwaitingDecision(viewer.ID) {
		return true
	}
	for _, approverID := range request.ApproverIDs() {
		if approverID == viewer.ID {
			return true
		}
	}
	for _, role := range viewerRoles {
		if role == models.RoleSuperAdmin || role == models.RoleAdmin {
			return true
		}
	}
	return false
}

// -----------------------------------------------------------------------------
// Persetujuan atasan & rekap seluruh karyawan
// -----------------------------------------------------------------------------

// Approvals mengembalikan pengajuan yang menunggu keputusan approver; bila status
// difilter selain PENDING, menampilkan pengajuan yang pernah ia putuskan
// (replikasi LeaveApprovalController@index).
func (s *leaveService) Approvals(ctx context.Context, approverID uint64, query dto.ApprovalsQuery) ([]dto.LeaveRequestResponse, int64, error) {
	params := pagination.New(query.Page, query.PerPage)
	status := dto.NormalizeLeaveStatus(query.Status)

	filter := repository.LeaveFilter{
		Search:              strings.TrimSpace(query.Search),
		OrderByStartDateAsc: true,
	}

	if status == "" || status == models.LeaveRequestStatusPending {
		awaiting := approverID
		filter.AwaitingApproverID = &awaiting
	} else {
		decidedBy := approverID
		filter.DecidedByApproverID = &decidedBy
		filter.Status = status
	}

	return s.list(ctx, filter, params, approverID)
}

// All mengembalikan rekap cuti seluruh karyawan (Super Admin & Admin).
// Meniru LeaveAllController: filter `year` default ke tahun berjalan.
func (s *leaveService) All(ctx context.Context, viewerID uint64, query dto.AllLeavesQuery) ([]dto.LeaveRequestResponse, int64, error) {
	params := pagination.New(query.Page, query.PerPage)

	filter := repository.LeaveFilter{
		Search:               strings.TrimSpace(query.Search),
		Status:               dto.NormalizeLeaveStatus(query.Status),
		OrderByStartDateDesc: true,
	}

	if divisionID, ok := parseUintQuery(query.Division); ok {
		filter.DivisionID = &divisionID
	}
	if leaveTypeID, ok := parseUintQuery(query.LeaveType); ok {
		filter.LeaveTypeID = &leaveTypeID
	}

	year := time.Now().Year()
	if parsed, ok := parseIntQuery(query.Year); ok {
		year = parsed
	}
	filter.Year = &year

	if from, err := ParseDate(strings.TrimSpace(query.From)); err == nil {
		filter.From = &from
	}
	if to, err := ParseDate(strings.TrimSpace(query.To)); err == nil {
		filter.To = &to
	}

	return s.list(ctx, filter, params, viewerID)
}

// parseUintQuery mengubah nilai query menjadi uint64 (ok=false bila kosong/palsu).
func parseUintQuery(value string) (uint64, bool) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return 0, false
	}
	parsed, err := strconv.ParseUint(trimmed, 10, 64)
	if err != nil {
		return 0, false
	}
	return parsed, true
}

// parseIntQuery mengubah nilai query menjadi int (ok=false bila kosong/palsu).
func parseIntQuery(value string) (int, bool) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return 0, false
	}
	parsed, err := strconv.Atoi(trimmed)
	if err != nil {
		return 0, false
	}
	return parsed, true
}

// Decide memproses keputusan atasan (APPROVED/REJECTED) dengan penguncian baris
// (SELECT ... FOR UPDATE) — replikasi LeaveRequestService::decide().
func (s *leaveService) Decide(ctx context.Context, approverID uint64, id uint64, decision string, notes string) (*dto.LeaveRequestResponse, error) {
	normalized := strings.ToUpper(strings.TrimSpace(decision))
	if normalized != models.LeaveRequestStatusApproved && normalized != models.LeaveRequestStatusRejected {
		return nil, apperror.Unprocessable(
			apperror.CodeLeavePeriodInvalid,
			"Keputusan approval hanya boleh APPROVED atau REJECTED.",
		)
	}

	trimmedNotes := strings.TrimSpace(notes)
	var updated *models.LeaveRequest

	err := s.leaves.Transaction(ctx, func(tx repository.LeaveRepository) error {
		locked, lockErr := tx.LockRequest(ctx, id)
		if lockErr != nil {
			if errors.Is(lockErr, repository.ErrNotFound) {
				return apperror.NotFound(msgLeaveNotFound)
			}
			return lockErr
		}

		if !locked.IsPending() {
			return apperror.Conflict(apperror.CodeLeaveAlreadyDecided, fmt.Sprintf(
				"Pengajuan cuti ini sudah diproses dengan status %s.", locked.StatusLabel()))
		}

		if locked.CurrentApproverID == nil || *locked.CurrentApproverID != approverID {
			return apperror.Forbidden(msgNotCurrentApprover).WithCode(apperror.CodeUnauthorizedLeaveApproval)
		}

		var actionErr error
		if normalized == models.LeaveRequestStatusRejected {
			actionErr = s.reject(ctx, tx, locked, approverID, trimmedNotes)
		} else {
			actionErr = s.approve(ctx, tx, locked, approverID, trimmedNotes)
		}
		if actionErr != nil {
			return actionErr
		}

		fresh, reloadErr := tx.FindRequest(ctx, id)
		if reloadErr != nil {
			return reloadErr
		}
		updated = fresh
		return nil
	})
	if err != nil {
		var appErr *apperror.Error
		if errors.As(err, &appErr) {
			return nil, appErr
		}
		return nil, apperror.Internal(err)
	}

	response := dto.NewLeaveRequestResponse(updated, s.cfg, approverID)
	return &response, nil
}

// reject menyimpan riwayat REJECTED lalu menandai pengajuan ditolak
// (current_approver_id dikosongkan, decided_at diisi).
func (s *leaveService) reject(ctx context.Context, tx repository.LeaveRepository, request *models.LeaveRequest, approverID uint64, notes string) error {
	now := time.Now()

	if err := tx.CreateHistory(ctx, &models.ApprovalHistory{
		LeaveRequestID: request.ID,
		ApproverID:     &approverID,
		Status:         models.LeaveApprovalStatusRejected,
		Notes:          stringPtr(notes),
		ActionAt:       &now,
	}); err != nil {
		return err
	}

	return tx.UpdateRequest(ctx, request.ID, map[string]any{
		"status":              models.LeaveRequestStatusRejected,
		"current_approver_id": nil,
		"decided_at":          now,
	})
}

// approve menyimpan riwayat APPROVED; bila belum tahap akhir, majukan ke approver
// berikutnya, jika sudah tahap akhir potong kuota dan tandai APPROVED.
func (s *leaveService) approve(ctx context.Context, tx repository.LeaveRepository, request *models.LeaveRequest, approverID uint64, notes string) error {
	now := time.Now()

	if err := tx.CreateHistory(ctx, &models.ApprovalHistory{
		LeaveRequestID: request.ID,
		ApproverID:     &approverID,
		Status:         models.LeaveApprovalStatusApproved,
		Notes:          stringPtr(notes),
		ActionAt:       &now,
	}); err != nil {
		return err
	}

	nextStep := int(request.CurrentStep) + 1
	if nextStep <= int(request.TotalSteps) {
		nextApproverID, err := s.resolveApproverID(ctx, request, nextStep)
		if err != nil {
			return err
		}
		if nextApproverID != nil {
			return tx.UpdateRequest(ctx, request.ID, map[string]any{
				"current_step":        uint8(nextStep),
				"current_approver_id": *nextApproverID,
			})
		}
	}

	return s.finalizeApproval(ctx, tx, request)
}

// finalizeApproval memotong kuota cuti (hanya bila jenis cuti mengonsumsi kuota
// tahunan) lalu menandai pengajuan APPROVED — replikasi finalizeApproval().
func (s *leaveService) finalizeApproval(ctx context.Context, tx repository.LeaveRepository, request *models.LeaveRequest) error {
	// Potong kuota tahunan hanya untuk jenis cuti yang memotongnya
	// (meniru LeaveRequestService::finalizeApproval Laravel). Jenis cuti lain
	// (sakit, melahirkan, duka, dsb.) langsung di-APPROVED tanpa menyentuh kuota.
	if request.LeaveType == nil || request.LeaveType.ConsumesAnnualQuota {
		if err := s.consumeQuota(ctx, tx, request); err != nil {
			return err
		}
	}

	return tx.UpdateRequest(ctx, request.ID, map[string]any{
		"status":              models.LeaveRequestStatusApproved,
		"current_approver_id": nil,
		"current_step":        request.TotalSteps,
		"decided_at":          time.Now(),
	})
}

// consumeQuota mengunci baris kuota (buat bila belum ada), memeriksa ulang sisa
// di dalam transaksi, lalu memotongnya memakai ekspresi SQL atomik.
func (s *leaveService) consumeQuota(ctx context.Context, tx repository.LeaveRepository, request *models.LeaveRequest) error {
	year := request.StartDate.Year()
	days := request.TotalDays

	balance, err := tx.LockBalance(ctx, request.UserID, year)
	if err != nil {
		if !errors.Is(err, repository.ErrNotFound) {
			return err
		}
		// Baris kuota belum ada -> buat dulu (kuota default), lalu kunci.
		if _, createErr := tx.FirstOrCreateBalance(ctx, request.UserID, year, uint16(s.cfg.LeaveDefaultQuota)); createErr != nil {
			return createErr
		}
		if balance, err = tx.LockBalance(ctx, request.UserID, year); err != nil {
			return err
		}
	}

	if balance.RemainingQuota < days {
		requesterName := ""
		if request.User != nil {
			requesterName = request.User.Name
		}
		return apperror.Unprocessable(apperror.CodeInsufficientLeaveBalance, fmt.Sprintf(
			"Sisa kuota cuti %s tidak mencukupi: tersisa %d hari, sedangkan pengajuan %d hari.",
			requesterName, balance.RemainingQuota, days))
	}

	return tx.ConsumeBalance(ctx, balance.ID, days)
}

// resolveApproverID mengambil approver pada tahap tertentu dari rantai tersimpan;
// approver yang sudah dihapus otomatis dilewati (mengembalikan nil).
func (s *leaveService) resolveApproverID(ctx context.Context, request *models.LeaveRequest, step int) (*uint64, error) {
	chain := request.ApproverIDs()

	for index := step - 1; index < len(chain); index++ {
		candidateID := chain[index]

		exists, err := s.staff.UserExists(ctx, candidateID)
		if err != nil {
			return nil, err
		}
		if exists {
			id := candidateID
			return &id, nil
		}
	}

	return nil, nil
}
