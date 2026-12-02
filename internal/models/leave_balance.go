package models

import "time"

// LeaveBalance memetakan tabel `leave_balances`.
// Unik per (user_id, year).
type LeaveBalance struct {
	ID             uint64    `gorm:"column:id;primaryKey" json:"id"`
	UserID         uint64    `gorm:"column:user_id;not null;index;uniqueIndex:uq_leave_balances_user_year" json:"user_id"`
	Year           uint16    `gorm:"column:year;not null;uniqueIndex:uq_leave_balances_user_year" json:"year"`
	TotalQuota     uint16    `gorm:"column:total_quota;default:0" json:"total_quota"`
	UsedQuota      uint16    `gorm:"column:used_quota;default:0" json:"used_quota"`
	RemainingQuota uint16    `gorm:"column:remaining_quota;default:0" json:"remaining_quota"`
	CreatedAt      time.Time `gorm:"column:created_at" json:"created_at"`
	UpdatedAt      time.Time `gorm:"column:updated_at" json:"updated_at"`

	User *User `gorm:"foreignKey:UserID;references:ID" json:"user,omitempty"`
}

// TableName menetapkan nama tabel eksplisit.
func (LeaveBalance) TableName() string { return "leave_balances" }
