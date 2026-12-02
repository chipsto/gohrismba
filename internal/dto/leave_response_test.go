package dto

import (
	"testing"

	"mbahris-api/internal/models"
)

func TestNewLeaveTypeResponseIncludesCategory(t *testing.T) {
	category := "primary_health"
	leaveType := models.LeaveType{
		ID:                  1,
		Name:                "Cuti Tahunan",
		Code:                "ANNUAL",
		Category:            &category,
		ConsumesAnnualQuota: true,
	}

	resp := NewLeaveTypeResponse(leaveType)

	if resp.Category == nil || *resp.Category != "primary_health" {
		t.Fatalf("category = %v, want primary_health", resp.Category)
	}
	if resp.CategoryLabel != "Cuti Utama & Kesehatan" {
		t.Fatalf("category_label = %q, want Cuti Utama & Kesehatan", resp.CategoryLabel)
	}
	if !resp.ConsumesAnnualQuota {
		t.Fatal("consumes_annual_quota harus true")
	}
}

func TestNewLeaveTypeResponseWithoutCategory(t *testing.T) {
	leaveType := models.LeaveType{
		ID:                  2,
		Name:                "Izin",
		Code:                "X",
		ConsumesAnnualQuota: false,
	}

	resp := NewLeaveTypeResponse(leaveType)

	if resp.Category != nil {
		t.Fatalf("category harus nil, got %v", resp.Category)
	}
	if resp.CategoryLabel != "" {
		t.Fatalf("category_label harus kosong, got %q", resp.CategoryLabel)
	}
	if resp.ConsumesAnnualQuota {
		t.Fatal("consumes_annual_quota harus false")
	}
}
