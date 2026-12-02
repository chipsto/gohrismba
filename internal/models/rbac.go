package models

import (
	"time"

	"gorm.io/gorm"
)

// UserModelType adalah nilai `model_type` yang ditulis Spatie untuk model User.
// Perhatikan double backslash karena ini literal string PHP: App\Models\User.
const UserModelType = "App\\Models\\User"

// RoleName mereplikasi App\Enums\RoleName.
type RoleName = string

const (
	RoleSuperAdmin       RoleName = "super-admin"
	RoleAdmin            RoleName = "admin"
	RoleGeneralManager   RoleName = "general-manager"
	RoleGeneralManagerHc RoleName = "general-manager-hc"
	RoleManager          RoleName = "manager"
	RoleStaff            RoleName = "staff"
	RoleDirektur         RoleName = "direktur"
)

// LeaveApproverRoles adalah peran yang berhak menyetujui cuti (rantai approval).
// Setara RoleName::leaveApproverValues().
var LeaveApproverRoles = []string{
	RoleManager,
	RoleGeneralManager,
	RoleGeneralManagerHc,
	RoleDirektur,
}

// LeaveApprovalViewerRoles adalah peran yang boleh MELIHAT menu persetujuan
// (approver + admin). Setara RoleName::leaveApprovalViewerValues().
var LeaveApprovalViewerRoles = append(
	append([]string{}, LeaveApproverRoles...),
	RoleSuperAdmin, RoleAdmin,
)

// UserManagerRoles adalah peran yang boleh mengakses manajemen user.
// Setara RoleName::userManagerValues().
var UserManagerRoles = []string{RoleSuperAdmin, RoleAdmin}

// Role memetakan tabel `roles` (Spatie) — READ-ONLY dari sisi API Go.
type Role struct {
	ID        uint64    `gorm:"column:id;primaryKey" json:"id"`
	Name      string    `gorm:"column:name;size:255;not null" json:"name"`
	GuardName string    `gorm:"column:guard_name;size:255;not null" json:"guard_name"`
	CreatedAt time.Time `gorm:"column:created_at" json:"created_at"`
	UpdatedAt time.Time `gorm:"column:updated_at" json:"updated_at"`
}

// TableName menetapkan nama tabel eksplisit.
func (Role) TableName() string { return "roles" }

// ModelHasRole memetakan pivot `model_has_roles` (Spatie) — READ-ONLY.
// Kunci utama gabungan: (role_id, model_type, model_id).
type ModelHasRole struct {
	RoleID    uint64 `gorm:"column:role_id;primaryKey" json:"role_id"`
	ModelType string `gorm:"column:model_type;size:255;primaryKey" json:"model_type"`
	ModelID   uint64 `gorm:"column:model_id;primaryKey" json:"model_id"`
}

// TableName menetapkan nama tabel eksplisit.
func (ModelHasRole) TableName() string { return "model_has_roles" }

// UserRoleNames mengambil daftar nama peran milik seorang user tanpa menyentuh
// tabel apa pun selain `roles` + `model_has_roles` (API_BLUEPRINT_GO.md §2.2).
func UserRoleNames(db *gorm.DB, userID uint64) ([]string, error) {
	var names []string
	err := db.Table("roles AS r").
		Select("r.name").
		Joins("JOIN model_has_roles mhr ON mhr.role_id = r.id").
		Where("mhr.model_type = ? AND mhr.model_id = ?", UserModelType, userID).
		Order("r.name ASC").
		Scan(&names).Error
	if err != nil {
		return nil, err
	}
	return names, nil
}

// UserHasAnyRole memeriksa apakah user memiliki salah satu peran yang diminta.
func UserHasAnyRole(db *gorm.DB, userID uint64, roles ...string) (bool, error) {
	if len(roles) == 0 {
		return false, nil
	}
	var count int64
	err := db.Table("roles AS r").
		Joins("JOIN model_has_roles mhr ON mhr.role_id = r.id").
		Where("mhr.model_type = ? AND mhr.model_id = ?", UserModelType, userID).
		Where("r.name IN ?", roles).
		Count(&count).Error
	if err != nil {
		return false, err
	}
	return count > 0, nil
}
