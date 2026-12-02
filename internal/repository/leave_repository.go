package repository

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"mbahris-api/internal/models"
	"mbahris-api/pkg/pagination"
)

// LeaveFilter menampung filter daftar pengajuan cuti (meniru scope Eloquent pada
// LeaveRequestController / LeaveApprovalController / LeaveAllController).
type LeaveFilter struct {
	// UserID membatasi ke pengajuan milik user tertentu (scope forUser).
	UserID *uint64
	// AwaitingApproverID membatasi ke pengajuan yang menunggu keputusan user ini.
	AwaitingApproverID *uint64
	// DecidedByApproverID membatasi ke pengajuan yang pernah diputuskan user ini.
	DecidedByApproverID *uint64

	Status      string
	Year        *int
	Search      string
	DivisionID  *uint64
	LeaveTypeID *uint64
	From        *time.Time
	To          *time.Time

	// Urutan hasil.
	OrderByStartDateAsc  bool
	OrderByStartDateDesc bool
	OrderByCreatedAtDesc bool
}

// LeaveRepository adalah kontrak akses data modul cuti
// (leave_types, leave_balances, leave_requests, approval_histories).
type LeaveRepository interface {
	// Jenis cuti
	ActiveLeaveTypes(ctx context.Context) ([]models.LeaveType, error)
	AllLeaveTypes(ctx context.Context) ([]models.LeaveType, error)
	FindLeaveType(ctx context.Context, id uint64) (*models.LeaveType, error)

	// Kuota cuti
	BalanceForUser(ctx context.Context, userID uint64, year int) (*models.LeaveBalance, error)
	FirstOrCreateBalance(ctx context.Context, userID uint64, year int, defaultQuota uint16) (*models.LeaveBalance, error)
	LockBalance(ctx context.Context, userID uint64, year int) (*models.LeaveBalance, error)
	ConsumeBalance(ctx context.Context, balanceID uint64, days uint16) error

	// Pengajuan cuti
	ExistsOverlapping(ctx context.Context, userID uint64, start, end time.Time) (bool, error)
	CreateRequest(ctx context.Context, request *models.LeaveRequest) error
	UpdateRequest(ctx context.Context, id uint64, fields map[string]any) error
	LockRequest(ctx context.Context, id uint64) (*models.LeaveRequest, error)
	FindRequest(ctx context.Context, id uint64) (*models.LeaveRequest, error)
	ListRequests(ctx context.Context, filter LeaveFilter, params pagination.Params) ([]models.LeaveRequest, int64, error)
	TeamConflicts(ctx context.Context, requester *models.User, start, end time.Time) ([]models.LeaveRequest, error)

	// Riwayat approval
	CreateHistory(ctx context.Context, history *models.ApprovalHistory) error

	// Transaction menjalankan fn dalam satu transaksi; tx adalah repository yang
	// terikat pada transaksi tersebut.
	Transaction(ctx context.Context, fn func(tx LeaveRepository) error) error
}

type leaveRepository struct {
	db *gorm.DB
}

// NewLeaveRepository membuat implementasi LeaveRepository berbasis GORM.
func NewLeaveRepository(db *gorm.DB) LeaveRepository {
	return &leaveRepository{db: db}
}

func (r *leaveRepository) withDB(db *gorm.DB) LeaveRepository {
	return &leaveRepository{db: db}
}

// Transaction meniru DB::transaction() Laravel.
func (r *leaveRepository) Transaction(ctx context.Context, fn func(tx LeaveRepository) error) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return fn(r.withDB(tx))
	})
}

// preloadRequest memuat seluruh relasi yang dipakai response API sekaligus
// (menghindari N+1 query).
func (r *leaveRepository) preloadRequest(query *gorm.DB) *gorm.DB {
	// histories.* dipakai untuk menampilkan timeline approval.
	historiesOrder := func(db *gorm.DB) *gorm.DB {
		return db.Order("action_at ASC").Order("id ASC")
	}

	return query.
		Preload("User.Division").
		Preload("User.SubDivision").
		Preload("LeaveType").
		Preload("CurrentApprover").
		Preload("DelegateToUser").
		Preload("ApprovalHistories", historiesOrder).
		Preload("ApprovalHistories.Approver")
}

// mapNotFound memetakan gorm.ErrRecordNotFound ke ErrNotFound.
func mapNotFound(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrNotFound
	}
	return err
}

// leaveRequestBaseQuery membangun kondisi rentang tanggal yang bertabrakan
// (meniru scopeOverlapping).
func leaveRequestBaseQuery(db *gorm.DB, start, end time.Time) *gorm.DB {
	return db.Where("start_date <= ?", end.Format("2006-01-02")).
		Where("end_date >= ?", start.Format("2006-01-02"))
}

// activeStatuses adalah status yang dianggap masih mengikat kuota.
var activeStatuses = []string{models.LeaveRequestStatusPending, models.LeaveRequestStatusApproved}

// -----------------------------------------------------------------------------
// Jenis cuti
// -----------------------------------------------------------------------------

// ActiveLeaveTypes mengambil jenis cuti aktif (scope active), diurutkan nama.
func (r *leaveRepository) ActiveLeaveTypes(ctx context.Context) ([]models.LeaveType, error) {
	types := []models.LeaveType{}
	err := r.db.WithContext(ctx).
		Where("is_active = ?", true).
		Order("name ASC").
		Find(&types).Error
	return types, err
}

// AllLeaveTypes mengambil seluruh jenis cuti, diurutkan nama.
func (r *leaveRepository) AllLeaveTypes(ctx context.Context) ([]models.LeaveType, error) {
	types := []models.LeaveType{}
	err := r.db.WithContext(ctx).Order("name ASC").Find(&types).Error
	return types, err
}

// FindLeaveType mengambil jenis cuti berdasarkan id.
func (r *leaveRepository) FindLeaveType(ctx context.Context, id uint64) (*models.LeaveType, error) {
	var leaveType models.LeaveType
	if err := r.db.WithContext(ctx).First(&leaveType, id).Error; err != nil {
		return nil, mapNotFound(err)
	}
	return &leaveType, nil
}

// -----------------------------------------------------------------------------
// Kuota cuti
// -----------------------------------------------------------------------------

// BalanceForUser mengambil kuota user pada tahun tertentu (tanpa membuat baru).
func (r *leaveRepository) BalanceForUser(ctx context.Context, userID uint64, year int) (*models.LeaveBalance, error) {
	var balance models.LeaveBalance
	err := r.db.WithContext(ctx).
		Where("user_id = ? AND year = ?", userID, year).
		First(&balance).Error
	if err != nil {
		return nil, mapNotFound(err)
	}
	return &balance, nil
}

// FirstOrCreateBalance meniru LeaveBalance::firstOrCreateForUser(): ambil kuota
// bila ada, jika belum ada buat dengan kuota default (config hris.leave.default_quota).
func (r *leaveRepository) FirstOrCreateBalance(ctx context.Context, userID uint64, year int, defaultQuota uint16) (*models.LeaveBalance, error) {
	balance, err := r.BalanceForUser(ctx, userID, year)
	if err == nil {
		return balance, nil
	}
	if !errors.Is(err, ErrNotFound) {
		return nil, err
	}

	created := &models.LeaveBalance{
		UserID:         userID,
		Year:           uint16(year),
		TotalQuota:     defaultQuota,
		UsedQuota:      0,
		RemainingQuota: defaultQuota,
	}

	if err := r.db.WithContext(ctx).Create(created).Error; err != nil {
		// Mungkin balapan dengan request lain -> coba ambil ulang.
		if existing, retryErr := r.BalanceForUser(ctx, userID, year); retryErr == nil {
			return existing, nil
		}
		return nil, err
	}

	return created, nil
}

// LockBalance mengunci baris kuota (SELECT ... FOR UPDATE) pada transaksi aktif.
func (r *leaveRepository) LockBalance(ctx context.Context, userID uint64, year int) (*models.LeaveBalance, error) {
	var balance models.LeaveBalance
	err := r.db.WithContext(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("user_id = ? AND year = ?", userID, year).
		First(&balance).Error
	if err != nil {
		return nil, mapNotFound(err)
	}
	return &balance, nil
}

// ConsumeBalance memotong kuota memakai ekspresi SQL atomik
// (used_quota + n, remaining_quota - n) seperti LeaveRequestService Laravel.
func (r *leaveRepository) ConsumeBalance(ctx context.Context, balanceID uint64, days uint16) error {
	return r.db.WithContext(ctx).
		Model(&models.LeaveBalance{}).
		Where("id = ?", balanceID).
		Updates(map[string]any{
			"used_quota":      gorm.Expr("used_quota + ?", days),
			"remaining_quota": gorm.Expr("remaining_quota - ?", days),
		}).Error
}

// -----------------------------------------------------------------------------
// Pengajuan cuti
// -----------------------------------------------------------------------------

// ExistsOverlapping memeriksa pengajuan aktif (PENDING/APPROVED) milik user yang
// bertabrakan dengan rentang tanggal (scope forUser + withActiveStatus + overlapping).
func (r *leaveRepository) ExistsOverlapping(ctx context.Context, userID uint64, start, end time.Time) (bool, error) {
	var count int64
	err := leaveRequestBaseQuery(r.db.WithContext(ctx).Model(&models.LeaveRequest{}), start, end).
		Where("user_id = ?", userID).
		Where("status IN ?", activeStatuses).
		Count(&count).Error
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

// CreateRequest menyimpan pengajuan baru.
func (r *leaveRepository) CreateRequest(ctx context.Context, request *models.LeaveRequest) error {
	return r.db.WithContext(ctx).Create(request).Error
}

// UpdateRequest memperbarui kolom tertentu pada pengajuan.
func (r *leaveRepository) UpdateRequest(ctx context.Context, id uint64, fields map[string]any) error {
	return r.db.WithContext(ctx).
		Model(&models.LeaveRequest{}).
		Where("id = ?", id).
		Updates(fields).Error
}

// LockRequest mengambil pengajuan dengan kunci baris (SELECT ... FOR UPDATE)
// beserta nama pemohon, dipakai di dalam transaksi keputusan.
func (r *leaveRepository) LockRequest(ctx context.Context, id uint64) (*models.LeaveRequest, error) {
	var request models.LeaveRequest
	err := r.db.WithContext(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Preload("User", func(db *gorm.DB) *gorm.DB { return db.Select("id", "name") }).
		Preload("LeaveType").
		First(&request, id).Error
	if err != nil {
		return nil, mapNotFound(err)
	}
	return &request, nil
}

// FindRequest mengambil pengajuan beserta seluruh relasi response.
func (r *leaveRepository) FindRequest(ctx context.Context, id uint64) (*models.LeaveRequest, error) {
	var request models.LeaveRequest
	if err := r.preloadRequest(r.db.WithContext(ctx)).First(&request, id).Error; err != nil {
		return nil, mapNotFound(err)
	}
	return &request, nil
}

// ListRequests mengambil daftar pengajuan dengan filter + pagination.
func (r *leaveRepository) ListRequests(ctx context.Context, filter LeaveFilter, params pagination.Params) ([]models.LeaveRequest, int64, error) {
	query := r.db.WithContext(ctx).Model(&models.LeaveRequest{})

	if filter.UserID != nil {
		query = query.Where("user_id = ?", *filter.UserID)
	}
	if filter.Status != "" {
		query = query.Where("status = ?", filter.Status)
	}
	if filter.LeaveTypeID != nil {
		query = query.Where("leave_type_id = ?", *filter.LeaveTypeID)
	}
	if filter.Year != nil {
		// Portabel & ramah indeks (setara whereYear Laravel).
		start := time.Date(*filter.Year, time.January, 1, 0, 0, 0, 0, time.UTC)
		query = query.Where("start_date >= ? AND start_date < ?", start, start.AddDate(1, 0, 0))
	}
	if filter.From != nil {
		query = query.Where("end_date >= ?", filter.From.Format("2006-01-02"))
	}
	if filter.To != nil {
		query = query.Where("start_date <= ?", filter.To.Format("2006-01-02"))
	}
	if filter.Search != "" {
		like := "%" + filter.Search + "%"
		query = query.Where("user_id IN (SELECT id FROM users WHERE name LIKE ? OR email LIKE ?)", like, like)
	}
	if filter.DivisionID != nil {
		query = query.Where("user_id IN (SELECT id FROM users WHERE division_id = ?)", *filter.DivisionID)
	}
	if filter.AwaitingApproverID != nil {
		query = query.
			Where("current_approver_id = ?", *filter.AwaitingApproverID).
			Where("status = ?", models.LeaveRequestStatusPending)
	}
	if filter.DecidedByApproverID != nil {
		query = query.Where(
			"id IN (SELECT leave_request_id FROM approval_histories WHERE approver_id = ? AND status IN ?)",
			*filter.DecidedByApproverID,
			[]string{models.LeaveApprovalStatusApproved, models.LeaveApprovalStatusRejected},
		)
	}

	var total int64
	if err := query.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}

	order := "created_at DESC, id DESC"
	switch {
	case filter.OrderByStartDateAsc:
		order = "start_date ASC, id ASC"
	case filter.OrderByStartDateDesc:
		order = "start_date DESC, id DESC"
	}

	rows := []models.LeaveRequest{}
	err := r.preloadRequest(query).
		Order(order).
		Offset(params.Offset()).
		Limit(params.Limit()).
		Find(&rows).Error
	if err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

// TeamConflicts mengambil jadwal tim (satu sub divisi, atau satu divisi bila sub
// divisi belum diisi) yang bertabrakan — meniru LeaveRequest::teamConflicts().
func (r *leaveRepository) TeamConflicts(ctx context.Context, requester *models.User, start, end time.Time) ([]models.LeaveRequest, error) {
	query := leaveRequestBaseQuery(r.db.WithContext(ctx).Model(&models.LeaveRequest{}), start, end).
		Where("user_id <> ?", requester.ID).
		Where("status IN ?", activeStatuses)

	switch {
	case requester.SubDivisionID != nil:
		query = query.Where("user_id IN (SELECT id FROM users WHERE sub_division_id = ?)", *requester.SubDivisionID)
	case requester.DivisionID != nil:
		query = query.Where("user_id IN (SELECT id FROM users WHERE division_id = ?)", *requester.DivisionID)
	default:
		query = query.Where("user_id IN (SELECT id FROM users WHERE division_id IS NULL)")
	}

	rows := []models.LeaveRequest{}
	err := query.
		Preload("User").
		Preload("LeaveType").
		Order("start_date ASC").
		Find(&rows).Error
	if err != nil {
		return nil, err
	}
	return rows, nil
}

// CreateHistory menyimpan baris riwayat approval.
func (r *leaveRepository) CreateHistory(ctx context.Context, history *models.ApprovalHistory) error {
	return r.db.WithContext(ctx).Create(history).Error
}
