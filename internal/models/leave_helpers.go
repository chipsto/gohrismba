package models

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"gorm.io/datatypes"
)

// Nama bulan singkat Bahasa Indonesia (locale `id`, sama dengan Carbon
// translatedFormat('d M Y') pada aplikasi Laravel).
var indonesianShortMonths = [...]string{
	"Jan", "Feb", "Mar", "Apr", "Mei", "Jun",
	"Jul", "Agu", "Sep", "Okt", "Nov", "Des",
}

// labelLeaveRequestStatus memetakan status pengajuan ke label tampilan
// (meniru App\Enums\LeaveRequestStatus::label()).
var labelLeaveRequestStatus = map[string]string{
	LeaveRequestStatusPending:   "Menunggu Persetujuan",
	LeaveRequestStatusApproved:  "Disetujui",
	LeaveRequestStatusRejected:  "Ditolak",
	LeaveRequestStatusCancelled: "Dibatalkan",
}

// labelLeaveApprovalStatus memetakan status riwayat approval ke label tampilan
// (meniru App\Enums\LeaveApprovalStatus::label()).
var labelLeaveApprovalStatus = map[string]string{
	LeaveApprovalStatusSubmitted: "Diajukan",
	LeaveApprovalStatusApproved:  "Disetujui",
	LeaveApprovalStatusRejected:  "Ditolak",
}

// LeaveRequestStatusLabel mengembalikan label ramah pengguna untuk status pengajuan.
func LeaveRequestStatusLabel(status string) string {
	if label, ok := labelLeaveRequestStatus[status]; ok {
		return label
	}
	return status
}

// LeaveApprovalStatusLabel mengembalikan label ramah pengguna untuk status riwayat.
func LeaveApprovalStatusLabel(status string) string {
	if label, ok := labelLeaveApprovalStatus[status]; ok {
		return label
	}
	return status
}

// labelLeaveTypeCategory memetakan slug kategori jenis cuti ke label tampilan
// (meniru App\Enums\LeaveTypeCategory::label()).
var labelLeaveTypeCategory = map[string]string{
	"primary_health": "Cuti Utama & Kesehatan",
	"family_special": "Cuti Keluarga & Keperluan Khusus",
	"civic_worship":  "Cuti Kewajiban & Ibadah",
}

// LeaveTypeCategoryLabel mengembalikan label kategori jenis cuti, atau slug asli
// bila kategori tidak dikenal.
func LeaveTypeCategoryLabel(category string) string {
	if label, ok := labelLeaveTypeCategory[category]; ok {
		return label
	}
	return category
}

// FormatPeriodLabel meniru LeaveRequest::periodLabel() -> "15 Des 2026 – 17 Des 2026".
func FormatPeriodLabel(start, end time.Time) string {
	return fmt.Sprintf("%s – %s", formatShortDate(start), formatShortDate(end))
}

func formatShortDate(t time.Time) string {
	month := int(t.Month())
	if month < 1 || month > 12 {
		month = 1
	}
	return fmt.Sprintf("%d %s %d", t.Day(), indonesianShortMonths[month-1], t.Year())
}

// StatusLabel mengembalikan label status pengajuan.
func (l LeaveRequest) StatusLabel() string { return LeaveRequestStatusLabel(l.Status) }

// IsPending menandakan pengajuan masih menunggu keputusan.
func (l LeaveRequest) IsPending() bool { return l.Status == LeaveRequestStatusPending }

// IsAwaitingDecision memeriksa apakah pengajuan menunggu keputusan user tertentu
// (meniru LeaveRequest::isAwaitingDecisionFrom()).
func (l LeaveRequest) IsAwaitingDecision(approverID uint64) bool {
	if !l.IsPending() || l.CurrentApproverID == nil {
		return false
	}
	return *l.CurrentApproverID == approverID
}

// ApproverIDs mengembalikan rantai approver tersimpan sebagai slice uint64
// (meniru LeaveRequest::approverIds()).
func (l LeaveRequest) ApproverIDs() []uint64 {
	return ParseApproverIDs(l.ApproverIDsJSON)
}

// ParseApproverIDs mengurai kolom JSON `approver_ids` menjadi []uint64.
// Nilai non-numerik / negatif dibuang agar aman.
func ParseApproverIDs(raw datatypes.JSON) []uint64 {
	if len(raw) == 0 {
		return nil
	}

	var parsed []any
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		return nil
	}

	ids := make([]uint64, 0, len(parsed))
	for _, item := range parsed {
		switch value := item.(type) {
		case float64:
			if value >= 0 {
				ids = append(ids, uint64(value))
			}
		case string:
			var id uint64
			if _, err := fmt.Sscanf(strings.TrimSpace(value), "%d", &id); err == nil {
				ids = append(ids, id)
			}
		}
	}

	return ids
}

// ApproverIDsJSON membentuk nilai JSON kolom `approver_ids` dari slice id.
func ApproverIDsJSON(ids []uint64) datatypes.JSON {
	parts := make([]string, 0, len(ids))
	for _, id := range ids {
		parts = append(parts, fmt.Sprintf("%d", id))
	}
	return datatypes.JSON([]byte("[" + strings.Join(parts, ",") + "]"))
}

// PeriodLabel membentuk label periode pengajuan.
func (l LeaveRequest) PeriodLabel() string { return FormatPeriodLabel(l.StartDate, l.EndDate) }

// UsagePercentage menghitung persentase pemakaian kuota (0-100),
// meniru LeaveBalance::usagePercentage().
func (b LeaveBalance) UsagePercentage() int {
	if b.TotalQuota <= 0 {
		return 0
	}
	percentage := int((float64(b.UsedQuota)/float64(b.TotalQuota))*100 + 0.5)
	if percentage > 100 {
		return 100
	}
	return percentage
}

// PlacementLabel membentuk label penempatan organisasi, mis. "IT › Infrastruktur".
// Relasi Division & SubDivision harus sudah di-preload.
func (u User) PlacementLabel() string {
	division := ""
	if u.Division != nil {
		division = u.Division.Name
		if division == "" {
			division = u.Division.Code
		}
	}

	if u.SubDivision != nil {
		if division == "" {
			division = "Tanpa Divisi"
		}
		return division + " › " + u.SubDivision.Name
	}

	if division == "" {
		return "Tanpa Divisi"
	}
	return division
}
