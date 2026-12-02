package repository

import (
	"context"
	"errors"

	"gorm.io/gorm"

	"mbahris-api/internal/models"
)

// StaffDirectoryRepository menampung query penelusuran atasan & rekan kerja
// yang dipakai rantai approval cuti serta endpoint `leaves/colleagues`.
type StaffDirectoryRepository interface {
	// ActiveUserByRole mengambil user aktif pertama dengan peran tertentu
	// (meniru LeaveApprovalChain::firstUserWithRole()).
	ActiveUserByRole(ctx context.Context, role string) (*models.User, error)
	// ActiveManagerOfSubDivision mengambil Manager aktif pada sub divisi
	// (meniru SubDivision::manager).
	ActiveManagerOfSubDivision(ctx context.Context, subDivisionID uint64) (*models.User, error)
	// ActiveGeneralManagerOfDivision mengambil General Manager aktif pada divisi
	// (meniru Division::generalManager).
	ActiveGeneralManagerOfDivision(ctx context.Context, divisionID uint64) (*models.User, error)
	// UserExists memeriksa keberadaan user (dipakai saat memajukan tahap approval).
	UserExists(ctx context.Context, id uint64) (bool, error)
	// ColleaguesOf mengambil rekan aktif: satu sub divisi bila pemohon memiliki
	// sub divisi, jika tidak satu divisi (meniru User::colleagues()).
	ColleaguesOf(ctx context.Context, user *models.User) ([]models.User, error)
}

type staffDirectoryRepository struct {
	db *gorm.DB
}

// NewStaffDirectoryRepository membuat implementasi berbasis GORM.
func NewStaffDirectoryRepository(db *gorm.DB) StaffDirectoryRepository {
	return &staffDirectoryRepository{db: db}
}

// roleSubQuery membatasi user yang memiliki peran tertentu (tanpa duplikasi baris).
const roleSubQuery = "id IN (SELECT mhr.model_id FROM model_has_roles mhr " +
	"JOIN roles r ON r.id = mhr.role_id WHERE r.name = ? AND mhr.model_type = ?)"

func (r *staffDirectoryRepository) ActiveUserByRole(ctx context.Context, role string) (*models.User, error) {
	var user models.User
	err := r.db.WithContext(ctx).
		Where("is_active = ?", true).
		Where(roleSubQuery, role, models.UserModelType).
		Order("id ASC").
		First(&user).Error
	return firstOrNotFound(&user, err)
}

func (r *staffDirectoryRepository) ActiveManagerOfSubDivision(ctx context.Context, subDivisionID uint64) (*models.User, error) {
	var user models.User
	err := r.db.WithContext(ctx).
		Where("is_active = ?", true).
		Where("sub_division_id = ?", subDivisionID).
		Where(roleSubQuery, models.RoleManager, models.UserModelType).
		Order("id ASC").
		First(&user).Error
	return firstOrNotFound(&user, err)
}

func (r *staffDirectoryRepository) ActiveGeneralManagerOfDivision(ctx context.Context, divisionID uint64) (*models.User, error) {
	var user models.User
	err := r.db.WithContext(ctx).
		Where("is_active = ?", true).
		Where("division_id = ?", divisionID).
		Where(roleSubQuery, models.RoleGeneralManager, models.UserModelType).
		Order("id ASC").
		First(&user).Error
	return firstOrNotFound(&user, err)
}

func (r *staffDirectoryRepository) UserExists(ctx context.Context, id uint64) (bool, error) {
	var count int64
	err := r.db.WithContext(ctx).
		Model(&models.User{}).
		Where("id = ?", id).
		Count(&count).Error
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

func (r *staffDirectoryRepository) ColleaguesOf(ctx context.Context, user *models.User) ([]models.User, error) {
	query := r.db.WithContext(ctx).
		Model(&models.User{}).
		Where("is_active = ?", true).
		Where("id <> ?", user.ID)

	if user.SubDivisionID != nil {
		query = query.Where("sub_division_id = ?", *user.SubDivisionID)
	} else if user.DivisionID != nil {
		query = query.Where("division_id = ?", *user.DivisionID)
	} else {
		query = query.Where("division_id IS NULL")
	}

	colleagues := []models.User{}
	if err := query.Order("name ASC").Find(&colleagues).Error; err != nil {
		return nil, err
	}
	return colleagues, nil
}

// firstOrNotFound memetakan gorm.ErrRecordNotFound ke ErrNotFound.
func firstOrNotFound(user *models.User, err error) (*models.User, error) {
	if err == nil {
		return user, nil
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	return nil, err
}
