package leave

import (
	"context"
	"errors"

	"mbahris-api/internal/models"
	"mbahris-api/internal/repository"
)

// ApprovalChain menentukan siapa saja atasan yang harus menyetujui pengajuan cuti
// — replikasi LeaveApprovalChain.php.
//
// Aturan:
//   - Staff   : Manager (kepala sub divisi) → General Manager (kepala divisi) → GM HC
//   - Manager : General Manager → GM HC
//   - Lainnya : GM HC → Direktur
//
// Tahap yang tidak dapat dipenuhi (atasan belum ditunjuk / nonaktif) otomatis
// dilewati, pemohon sendiri dan duplikat dibuang.
type ApprovalChain struct {
	staff repository.StaffDirectoryRepository
}

// NewApprovalChain membuat ApprovalChain.
func NewApprovalChain(staff repository.StaffDirectoryRepository) *ApprovalChain {
	return &ApprovalChain{staff: staff}
}

// ApproversFor mengembalikan daftar approver berurutan untuk pemohon.
// `roles` adalah daftar peran pemohon (hasil query model_has_roles).
func (c *ApprovalChain) ApproversFor(ctx context.Context, requester *models.User, roles []string) ([]models.User, error) {
	hasRole := func(role string) bool {
		for _, owned := range roles {
			if owned == role {
				return true
			}
		}
		return false
	}

	var candidates []*models.User

	switch {
	case hasRole(models.RoleStaff):
		manager, err := c.subDivisionManager(ctx, requester)
		if err != nil {
			return nil, err
		}
		gm, err := c.divisionGeneralManager(ctx, requester)
		if err != nil {
			return nil, err
		}
		gmHc, err := c.firstWithRole(ctx, models.RoleGeneralManagerHc)
		if err != nil {
			return nil, err
		}
		candidates = []*models.User{manager, gm, gmHc}

	case hasRole(models.RoleManager):
		gm, err := c.divisionGeneralManager(ctx, requester)
		if err != nil {
			return nil, err
		}
		gmHc, err := c.firstWithRole(ctx, models.RoleGeneralManagerHc)
		if err != nil {
			return nil, err
		}
		candidates = []*models.User{gm, gmHc}

	default:
		gmHc, err := c.firstWithRole(ctx, models.RoleGeneralManagerHc)
		if err != nil {
			return nil, err
		}
		direktur, err := c.firstWithRole(ctx, models.RoleDirektur)
		if err != nil {
			return nil, err
		}
		candidates = []*models.User{gmHc, direktur}
	}

	return normalizeApprovers(candidates, requester), nil
}

// subDivisionManager mengambil Manager aktif pada sub divisi pemohon
// (null bila sub divisi belum punya Manager / Managernya nonaktif).
func (c *ApprovalChain) subDivisionManager(ctx context.Context, requester *models.User) (*models.User, error) {
	if requester.SubDivisionID == nil {
		return nil, nil
	}
	return optionalUser(c.staff.ActiveManagerOfSubDivision(ctx, *requester.SubDivisionID))
}

// divisionGeneralManager mengambil General Manager aktif pada divisi pemohon.
func (c *ApprovalChain) divisionGeneralManager(ctx context.Context, requester *models.User) (*models.User, error) {
	if requester.DivisionID == nil {
		return nil, nil
	}
	return optionalUser(c.staff.ActiveGeneralManagerOfDivision(ctx, *requester.DivisionID))
}

// firstWithRole mengambil user aktif pertama dengan peran tertentu.
func (c *ApprovalChain) firstWithRole(ctx context.Context, role string) (*models.User, error) {
	return optionalUser(c.staff.ActiveUserByRole(ctx, role))
}

// optionalUser mengubah ErrNotFound menjadi nil (tahap dilewati), error lain diteruskan.
func optionalUser(user *models.User, err error) (*models.User, error) {
	if err == nil {
		return user, nil
	}
	if errors.Is(err, repository.ErrNotFound) {
		return nil, nil
	}
	return nil, err
}

// normalizeApprovers membuang approver kosong, pemohon sendiri, dan duplikat.
func normalizeApprovers(candidates []*models.User, requester *models.User) []models.User {
	approvers := make([]models.User, 0, len(candidates))
	seen := make(map[uint64]struct{}, len(candidates))

	for _, candidate := range candidates {
		if candidate == nil || candidate.ID == requester.ID {
			continue
		}
		if _, exists := seen[candidate.ID]; exists {
			continue
		}
		seen[candidate.ID] = struct{}{}
		approvers = append(approvers, *candidate)
	}

	return approvers
}
