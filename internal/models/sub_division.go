package models

import "time"

// SubDivision memetakan tabel `sub_divisions`.
type SubDivision struct {
	ID          uint64    `gorm:"column:id;primaryKey" json:"id"`
	DivisionID  uint64    `gorm:"column:division_id;not null;index" json:"division_id"`
	Name        string    `gorm:"column:name;size:255;not null" json:"name"`
	Code        string    `gorm:"column:code;size:20;not null;uniqueIndex" json:"code"`
	Description *string   `gorm:"column:description;size:255" json:"description"`
	IsActive    bool      `gorm:"column:is_active;default:true" json:"is_active"`
	CreatedAt   time.Time `gorm:"column:created_at" json:"created_at"`
	UpdatedAt   time.Time `gorm:"column:updated_at" json:"updated_at"`

	// Relasi ke induk divisi (FK sub_divisions.division_id -> divisions.id).
	Division *Division `gorm:"foreignKey:DivisionID;references:ID" json:"division,omitempty"`
	// Manager adalah user dengan peran `manager` pada sub divisi ini.
	Manager *User `gorm:"-" json:"manager,omitempty"`
	// Staff adalah daftar user dengan peran `staff` pada sub divisi ini.
	Staff []User `gorm:"-" json:"staff,omitempty"`
}

// TableName menetapkan nama tabel eksplisit.
func (SubDivision) TableName() string { return "sub_divisions" }
