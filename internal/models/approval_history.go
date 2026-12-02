package models

import "time"

// LeaveApprovalStatus mereplikasi App\Enums\LeaveApprovalStatus.
type LeaveApprovalStatus = string

const (
	LeaveApprovalStatusSubmitted LeaveApprovalStatus = "SUBMITTED"
	LeaveApprovalStatusApproved  LeaveApprovalStatus = "APPROVED"
	LeaveApprovalStatusRejected  LeaveApprovalStatus = "REJECTED"
)

// ApprovalHistory memetakan tabel `approval_histories`.
type ApprovalHistory struct {
	ID             uint64     `gorm:"column:id;primaryKey" json:"id"`
	LeaveRequestID uint64     `gorm:"column:leave_request_id;not null;index" json:"leave_request_id"`
	ApproverID     *uint64    `gorm:"column:approver_id;index" json:"approver_id"`
	Status         string     `gorm:"column:status;size:20;not null" json:"status"`
	Notes          *string    `gorm:"column:notes;type:text" json:"notes"`
	ActionAt       *time.Time `gorm:"column:action_at" json:"action_at"`
	CreatedAt      time.Time  `gorm:"column:created_at" json:"created_at"`
	UpdatedAt      time.Time  `gorm:"column:updated_at" json:"updated_at"`

	// Relasi (untuk preload query).
	LeaveRequest *LeaveRequest `gorm:"foreignKey:LeaveRequestID;references:ID" json:"leave_request,omitempty"`
	Approver     *User         `gorm:"foreignKey:ApproverID;references:ID" json:"approver,omitempty"`
}

// TableName menetapkan nama tabel eksplisit.
func (ApprovalHistory) TableName() string { return "approval_histories" }
