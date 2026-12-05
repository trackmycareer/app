package review

import (
	"testing"

	"github.com/trackmycareer/app/pkg/types"
)

// d parses a constant test date. A typo yields the zero date and a failing case.
func d(s string) types.Date {
	out, _ := types.ParseDate(s)
	return out
}

func dp(s string) *types.Date {
	out := d(s)
	return &out
}

func TestNextOccurrence(t *testing.T) {
	today := d("2026-12-04")

	tests := []struct {
		name      string
		months    []int
		nextDate  *types.Date
		today     types.Date
		want      string
		wantExact bool
		wantOK    bool
	}{
		// The contract's edge table (today is 4 December 2026 in every row).
		{"months only", []int{1, 7}, nil, today, "2027-01-01", false, true},
		{"future exact date", []int{1, 7}, dp("2027-01-20"), today, "2027-01-20", true, true},
		{"past exact date falls back to months", []int{1, 7}, dp("2026-11-01"), today, "2027-01-01", false, true},
		{"this month has passed", []int{12}, nil, today, "2027-12-01", false, true},
		{"exact date overrides an earlier month", []int{1}, dp("2027-03-20"), today, "2027-03-20", true, true},
		{"exact date today counts", []int{2}, dp("2026-12-04"), today, "2026-12-04", true, true},

		// Further edges.
		{"first of month today counts", []int{12}, nil, d("2026-12-01"), "2026-12-01", false, true},
		{"crosses the year", []int{2}, nil, d("2026-12-31"), "2027-02-01", false, true},
		{"unsorted months", []int{11, 3}, nil, today, "2027-03-01", false, true},
		{"no months and no date", nil, nil, today, "", false, false},
		{"no months and a past date", nil, dp("2026-01-01"), today, "", false, false},
		{"no months but a future date", nil, dp("2027-05-05"), today, "2027-05-05", true, true},
		{"out of range months are ignored", []int{0, 13}, nil, today, "", false, false},
		{"leap day today", []int{3}, nil, d("2028-02-29"), "2028-03-01", false, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, exact, ok := NextOccurrence(tt.months, tt.nextDate, tt.today)
			if ok != tt.wantOK {
				t.Fatalf("ok = %v, want %v", ok, tt.wantOK)
			}
			if !ok {
				return
			}
			if got.String() != tt.want || exact != tt.wantExact {
				t.Errorf("got %s exact=%v, want %s exact=%v", got, exact, tt.want, tt.wantExact)
			}
		})
	}
}

func TestPreviousOccurrence(t *testing.T) {
	tests := []struct {
		name   string
		months []int
		before types.Date
		want   string
		wantOK bool
	}{
		{"previous half year", []int{1, 7}, d("2027-01-01"), "2026-07-01", true},
		{"strictly before", []int{1, 7}, d("2026-07-01"), "2026-01-01", true},
		{"same month later day", []int{12}, d("2026-12-04"), "2026-12-01", true},
		{"one month a year ago", []int{1}, d("2027-01-01"), "2026-01-01", true},
		{"no months", nil, d("2027-01-01"), "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := PreviousOccurrence(tt.months, tt.before)
			if ok != tt.wantOK {
				t.Fatalf("ok = %v, want %v", ok, tt.wantOK)
			}
			if ok && got.String() != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}

func TestReminderFrom(t *testing.T) {
	tests := []struct {
		occ  string
		lead int
		want string
	}{
		{"2027-01-01", 4, "2026-12-04"},
		{"2027-01-01", 2, "2026-12-18"},
		{"2027-01-01", 6, "2026-11-20"},
		{"2027-03-28", 2, "2027-03-14"}, // across a daylight saving change: dates only
	}
	for _, tt := range tests {
		if got := ReminderFrom(d(tt.occ), tt.lead); got.String() != tt.want {
			t.Errorf("ReminderFrom(%s, %d) = %s, want %s", tt.occ, tt.lead, got, tt.want)
		}
	}
}

func TestDaysBetween(t *testing.T) {
	if got := daysBetween(d("2026-12-04"), d("2027-01-01")); got != 28 {
		t.Errorf("got %d, want 28", got)
	}
	if got := daysBetween(d("2026-12-04"), d("2026-12-04")); got != 0 {
		t.Errorf("got %d, want 0", got)
	}
	if got := daysBetween(d("2026-12-04"), d("2026-12-01")); got != -3 {
		t.Errorf("got %d, want -3", got)
	}
}
