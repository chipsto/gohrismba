package leave

import (
	"testing"
	"time"
)

func date(value string) time.Time {
	parsed, err := time.Parse(DateLayout, value)
	if err != nil {
		panic(err)
	}
	return parsed
}

func TestWorkingDayCalculatorCount(t *testing.T) {
	calculator := NewWorkingDayCalculator()

	cases := []struct {
		name       string
		start, end string
		want       int
	}{
		// 2026-11-30 (Senin) .. 2026-12-04 (Jumat) => 5 hari kerja.
		{"Senin sampai Jumat", "2026-11-30", "2026-12-04", 5},
		// Sabtu 2026-11-28 .. Minggu 2026-11-29 => 0 hari kerja.
		{"akhir pekan saja", "2026-11-28", "2026-11-29", 0},
		// Sabtu .. Senin (30 Nov) => hanya Senin.
		{"Sabtu sampai Senin", "2026-11-28", "2026-11-30", 1},
		// Satu hari kerja.
		{"satu hari kerja", "2026-12-01", "2026-12-01", 1},
		// Rentang terbalik.
		{"rentang terbalik", "2026-12-04", "2026-12-01", 0},
		// Dua minggu penuh: 5 + 5 = 10 hari kerja.
		{"dua minggu penuh", "2026-11-30", "2026-12-11", 10},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := calculator.Count(date(tc.start), date(tc.end))
			if got != tc.want {
				t.Fatalf("Count(%s, %s) = %d, want %d", tc.start, tc.end, got, tc.want)
			}
		})
	}
}

func TestWorkingDayCalculatorDates(t *testing.T) {
	calculator := NewWorkingDayCalculator()

	dates := calculator.Dates(date("2026-11-27"), date("2026-11-30"))
	// 27 Nov 2026 = Jumat, 28-29 akhir pekan, 30 = Senin.
	want := []string{"2026-11-27", "2026-11-30"}

	if len(dates) != len(want) {
		t.Fatalf("Dates() = %v, want %v", dates, want)
	}
	for i := range want {
		if dates[i] != want[i] {
			t.Fatalf("Dates()[%d] = %s, want %s", i, dates[i], want[i])
		}
	}
}

func TestWorkingDayCalculatorIsWeekend(t *testing.T) {
	calculator := NewWorkingDayCalculator()

	cases := map[string]bool{
		"2026-11-28": true,  // Sabtu
		"2026-11-29": true,  // Minggu
		"2026-11-30": false, // Senin
		"2026-12-04": false, // Jumat
	}

	for value, want := range cases {
		if got := calculator.IsWeekend(date(value)); got != want {
			t.Fatalf("IsWeekend(%s) = %v, want %v", value, got, want)
		}
	}
}
