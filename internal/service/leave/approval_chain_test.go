package leave

import (
	"context"
	"testing"

	"mbahris-api/internal/models"
	"mbahris-api/internal/repository"
)

// fakeStaffDirectory adalah implementasi repository.StaffDirectoryRepository untuk pengujian.
type fakeStaffDirectory struct {
	byRole               map[string]*models.User
	managerBySubDivision map[uint64]*models.User
	gmByDivision         map[uint64]*models.User
}

func newFakeStaffDirectory() *fakeStaffDirectory {
	return &fakeStaffDirectory{
		byRole:               map[string]*models.User{},
		managerBySubDivision: map[uint64]*models.User{},
		gmByDivision:         map[uint64]*models.User{},
	}
}

func (f *fakeStaffDirectory) ActiveUserByRole(_ context.Context, role string) (*models.User, error) {
	if user, ok := f.byRole[role]; ok {
		return user, nil
	}
	return nil, repository.ErrNotFound
}

func (f *fakeStaffDirectory) ActiveManagerOfSubDivision(_ context.Context, subDivisionID uint64) (*models.User, error) {
	if user, ok := f.managerBySubDivision[subDivisionID]; ok {
		return user, nil
	}
	return nil, repository.ErrNotFound
}

func (f *fakeStaffDirectory) ActiveGeneralManagerOfDivision(_ context.Context, divisionID uint64) (*models.User, error) {
	if user, ok := f.gmByDivision[divisionID]; ok {
		return user, nil
	}
	return nil, repository.ErrNotFound
}

func (f *fakeStaffDirectory) UserExists(_ context.Context, id uint64) (bool, error) {
	return id != 0, nil
}

func (f *fakeStaffDirectory) ColleaguesOf(_ context.Context, _ *models.User) ([]models.User, error) {
	return nil, nil
}

func userWith(id uint64, name string, divisionID, subDivisionID *uint64) *models.User {
	return &models.User{ID: id, Name: name, DivisionID: divisionID, SubDivisionID: subDivisionID}
}

func ptrUint64(value uint64) *uint64 { return &value }

func approverIDs(approvers []models.User) []uint64 {
	ids := make([]uint64, 0, len(approvers))
	for _, approver := range approvers {
		ids = append(ids, approver.ID)
	}
	return ids
}

func equalIDs(got []uint64, want []uint64) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range want {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

func TestApprovalChainStaffWithManager(t *testing.T) {
	staff := newFakeStaffDirectory()
	staff.managerBySubDivision[6] = userWith(20, "Manager IT", ptrUint64(3), ptrUint64(6))
	staff.gmByDivision[3] = userWith(4, "GM IT", ptrUint64(3), nil)
	staff.byRole[models.RoleGeneralManagerHc] = userWith(8, "GM HC", ptrUint64(1), nil)

	chain := NewApprovalChain(staff)
	requester := userWith(9, "Staff Infrastruktur", ptrUint64(3), ptrUint64(6))

	approvers, err := chain.ApproversFor(context.Background(), requester, []string{models.RoleStaff})
	if err != nil {
		t.Fatalf("ApproversFor() error: %v", err)
	}

	if got, want := approverIDs(approvers), []uint64{20, 4, 8}; !equalIDs(got, want) {
		t.Fatalf("approvers = %v, want %v", got, want)
	}
}

func TestApprovalChainSkipsMissingManager(t *testing.T) {
	staff := newFakeStaffDirectory()
	// Sub divisi belum punya Manager -> langsung ke General Manager.
	staff.gmByDivision[3] = userWith(4, "GM IT", ptrUint64(3), nil)
	staff.byRole[models.RoleGeneralManagerHc] = userWith(8, "GM HC", ptrUint64(1), nil)

	chain := NewApprovalChain(staff)
	requester := userWith(9, "Staff Infrastruktur", ptrUint64(3), ptrUint64(6))

	approvers, err := chain.ApproversFor(context.Background(), requester, []string{models.RoleStaff})
	if err != nil {
		t.Fatalf("ApproversFor() error: %v", err)
	}

	if got, want := approverIDs(approvers), []uint64{4, 8}; !equalIDs(got, want) {
		t.Fatalf("approvers = %v, want %v (Manager harus dilewati)", got, want)
	}
}

func TestApprovalChainExcludesRequesterAndDuplicates(t *testing.T) {
	staff := newFakeStaffDirectory()
	// Manager sub divisi kebetulan pemohon sendiri -> dibuang.
	staff.managerBySubDivision[6] = userWith(9, "Staff Infrastruktur", ptrUint64(3), ptrUint64(6))
	// GM divisi sama dengan GM HC -> duplikat dibuang.
	staff.gmByDivision[3] = userWith(8, "GM HC", ptrUint64(3), nil)
	staff.byRole[models.RoleGeneralManagerHc] = userWith(8, "GM HC", ptrUint64(1), nil)

	chain := NewApprovalChain(staff)
	requester := userWith(9, "Staff Infrastruktur", ptrUint64(3), ptrUint64(6))

	approvers, err := chain.ApproversFor(context.Background(), requester, []string{models.RoleStaff})
	if err != nil {
		t.Fatalf("ApproversFor() error: %v", err)
	}

	if got, want := approverIDs(approvers), []uint64{8}; !equalIDs(got, want) {
		t.Fatalf("approvers = %v, want %v", got, want)
	}
}

func TestApprovalChainManagerRole(t *testing.T) {
	staff := newFakeStaffDirectory()
	staff.gmByDivision[3] = userWith(4, "GM IT", ptrUint64(3), nil)
	staff.byRole[models.RoleGeneralManagerHc] = userWith(8, "GM HC", ptrUint64(1), nil)

	chain := NewApprovalChain(staff)
	requester := userWith(6, "Manager IT", ptrUint64(3), ptrUint64(6))

	approvers, err := chain.ApproversFor(context.Background(), requester, []string{models.RoleManager})
	if err != nil {
		t.Fatalf("ApproversFor() error: %v", err)
	}

	if got, want := approverIDs(approvers), []uint64{4, 8}; !equalIDs(got, want) {
		t.Fatalf("approvers = %v, want %v", got, want)
	}
}

func TestApprovalChainGeneralManagerRole(t *testing.T) {
	staff := newFakeStaffDirectory()
	staff.byRole[models.RoleGeneralManagerHc] = userWith(8, "GM HC", ptrUint64(1), nil)
	staff.byRole[models.RoleDirektur] = userWith(3, "Direktur Utama", ptrUint64(6), nil)

	chain := NewApprovalChain(staff)
	requester := userWith(4, "GM IT", ptrUint64(3), nil)

	approvers, err := chain.ApproversFor(context.Background(), requester, []string{models.RoleGeneralManager})
	if err != nil {
		t.Fatalf("ApproversFor() error: %v", err)
	}

	if got, want := approverIDs(approvers), []uint64{8, 3}; !equalIDs(got, want) {
		t.Fatalf("approvers = %v, want %v", got, want)
	}
}

func TestApprovalChainWithoutAnyApprover(t *testing.T) {
	staff := newFakeStaffDirectory()
	chain := NewApprovalChain(staff)
	requester := userWith(9, "Staff Infrastruktur", ptrUint64(3), ptrUint64(6))

	approvers, err := chain.ApproversFor(context.Background(), requester, []string{models.RoleStaff})
	if err != nil {
		t.Fatalf("ApproversFor() error: %v", err)
	}
	if len(approvers) != 0 {
		t.Fatalf("approvers = %v, want kosong", approverIDs(approvers))
	}
}
