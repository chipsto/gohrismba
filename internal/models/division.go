package models

import "time"

// Division memetakan tabel `divisions`.
type Division struct {
	ID          uint64    `gorm:"column:id;primaryKey" json:"id"`
	Name        string    `gorm:"column:name;size:255;not null" json:"name"`
	Code        string    `gorm:"column:code;size:20;not null;uniqueIndex" json:"code"`
	Description *string   `gorm:"column:description;size:255" json:"description"`
	IsActive    bool      `gorm:"column:is_active;default:true" json:"is_active"`
	CreatedAt   time.Time `gorm:"column:created_at" json:"created_at"`
	UpdatedAt   time.Time `gorm:"column:updated_at" json:"updated_at"`

	// Relasi 1 divisi -> banyak sub divisi (FK sub_divisions.division_id).
	SubDivisions []SubDivision `gorm:"foreignKey:DivisionID;references:ID" json:"sub_divisions,omitempty"`
	// GeneralManager adalah user dengan peran `general-manager` pada divisi ini.
	GeneralManager *User `gorm:"-" json:"general_manager,omitempty"`
}

// TableName menetapkan nama tabel eksplisit.
func (Division) TableName() string { return "divisions" }
