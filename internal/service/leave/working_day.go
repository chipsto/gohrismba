// Package leave menampung aturan bisnis modul cuti — replikasi dari
// app/Services/Leave/* pada aplikasi Laravel.
package leave

import "time"

// WorkingDayCalculator menghitung hari cuti berdasarkan hari kerja
// (Sabtu & Minggu dikecualikan) — replikasi WorkingDayCalculator.php.
type WorkingDayCalculator struct{}

// NewWorkingDayCalculator membuat WorkingDayCalculator.
func NewWorkingDayCalculator() *WorkingDayCalculator { return &WorkingDayCalculator{} }

// IsWeekend menandakan Sabtu/Minggu (ISO-8601: 6 = Sabtu, 7 = Minggu).
func (WorkingDayCalculator) IsWeekend(date time.Time) bool {
	switch date.Weekday() {
	case time.Saturday, time.Sunday:
		return true
	default:
		return false
	}
}

// Dates mengembalikan daftar tanggal hari kerja (format Y-m-d) pada rentang
// inklusif. Rentang terbalik menghasilkan slice kosong.
func (c WorkingDayCalculator) Dates(start, end time.Time) []string {
	start = StartOfDay(start)
	end = StartOfDay(end)

	dates := []string{}
	if end.Before(start) {
		return dates
	}

	for cursor := start; !cursor.After(end); cursor = cursor.AddDate(0, 0, 1) {
		if !c.IsWeekend(cursor) {
			dates = append(dates, cursor.Format(DateLayout))
		}
	}

	return dates
}

// Count mengembalikan jumlah hari kerja pada rentang inklusif.
func (c WorkingDayCalculator) Count(start, end time.Time) int {
	return len(c.Dates(start, end))
}

// DateLayout adalah format tanggal API (DATE tanpa waktu), sama seperti Laravel.
const DateLayout = "2006-01-02"

// StartOfDay memotong waktu ke awal hari (setara startOfDay() Carbon).
func StartOfDay(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

// ParseDate mengurai tanggal format Y-m-d (setara CarbonImmutable::parse()).
func ParseDate(value string) (time.Time, error) {
	return time.Parse(DateLayout, value)
}
