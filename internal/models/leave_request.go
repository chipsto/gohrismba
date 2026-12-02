package models

import (
	"time"

	"gorm.io/datatypes"
)

// LeaveRequestStatus mereplikasi App\Enums\LeaveRequestStatus.
type LeaveRequestStatus = string

const (
	LeaveRequestStatusPending   LeaveRequestStatus = "PENDING"
	LeaveRequestStatusApproved  LeaveRequestStatus = "APPROVED"
	LeaveRequestStatusRejected  LeaveRequestStatus = "REJECTED"
	LeaveRequestStatusCancelled LeaveRequestStatus = "CANCELLED"
)

// LeaveRequest memetakan tabel `leave_requests`.
type LeaveRequest struct {
	ID                uint64         `gorm:"column:id;primaryKey" json:"id"`
	UserID            uint64         `gorm:"column:user_id;not null;index" json:"user_id"`
	LeaveTypeID       uint64         `gorm:"column:leave_type_id;not null;index" json:"leave_type_id"`
	StartDate         time.Time      `gorm:"column:start_date;type:date;not null" json:"start_date"`
	EndDate           time.Time      `gorm:"column:end_date;type:date;not null" json:"end_date"`
	TotalDays         uint16         `gorm:"column:total_days;not null" json:"total_days"`
	Reason            string         `gorm:"column:reason;type:text;not null" json:"reason"`
	AttachmentURL     *string        `gorm:"column:attachment_url;size:255" json:"attachment_url"`
	DelegateToUserID  *uint64        `gorm:"column:delegate_to_user_id;index" json:"delegate_to_user_id"`
	Status            string         `gorm:"column:status;size:20;not null;default:PENDING" json:"status"`
	CurrentApproverID *uint64        `gorm:"column:current_approver_id;index" json:"current_approver_id"`
	ApproverIDsJSON   datatypes.JSON `gorm:"column:approver_ids" json:"approver_ids"`
	CurrentStep       uint8          `gorm:"column:current_step;not null;default:1" json:"current_step"`
	TotalSteps        uint8          `gorm:"column:total_steps;not null;default:1" json:"total_steps"`
	DecidedAt         *time.Time     `gorm:"column:decided_at" json:"decided_at"`
	CreatedAt         time.Time      `gorm:"column:created_at" json:"created_at"`
	UpdatedAt         time.Time      `gorm:"column:updated_at" json:"updated_at"`

	// Relasi (untuk preload query).
	User              *User             `gorm:"foreignKey:UserID;references:ID" json:"user,omitempty"`
	LeaveType         *LeaveType        `gorm:"foreignKey:LeaveTypeID;references:ID" json:"leave_type,omitempty"`
	CurrentApprover   *User             `gorm:"foreignKey:CurrentApproverID;references:ID" json:"current_approver,omitempty"`
	DelegateToUser    *User             `gorm:"foreignKey:DelegateToUserID;references:ID" json:"delegate_to_user,omitempty"`
	ApprovalHistories []ApprovalHistory `gorm:"foreignKey:LeaveRequestID;references:ID" json:"approval_histories,omitempty"`
}

// TableName menetapkan nama tabel eksplisit.
func (LeaveRequest) TableName() string { return "leave_requests" }
