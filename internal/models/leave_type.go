package models

import "time"

// LeaveType memetakan tabel `leave_types`.
type LeaveType struct {
	ID                  uint64    `gorm:"column:id;primaryKey" json:"id"`
	Name                string    `gorm:"column:name;size:255;not null" json:"name"`
	Code                string    `gorm:"column:code;size:30;not null;uniqueIndex" json:"code"`
	Category            *string   `gorm:"column:category;size:50" json:"category"`
	Description         *string   `gorm:"column:description;size:255" json:"description"`
	MaxDaysPerRequest   *uint16   `gorm:"column:max_days_per_request" json:"max_days_per_request"`
	RequiresAttachment  bool      `gorm:"column:requires_attachment;default:false" json:"requires_attachment"`
	ConsumesAnnualQuota bool      `gorm:"column:consumes_annual_quota;default:true" json:"consumes_annual_quota"`
	IsActive            bool      `gorm:"column:is_active;default:true" json:"is_active"`
	CreatedAt           time.Time `gorm:"column:created_at" json:"created_at"`
	UpdatedAt           time.Time `gorm:"column:updated_at" json:"updated_at"`
}

// TableName menetapkan nama tabel eksplisit.
func (LeaveType) TableName() string { return "leave_types" }
