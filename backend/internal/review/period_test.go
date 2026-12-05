package review

import (
	"testing"

	"github.com/trackmycareer/app/pkg/types"
)

func TestSuggestPeriod(t *testing.T) {
	today := d("2026-12-04")

	tests := []struct {
		name       string
		roleStart  types.Date
		lastEnd    *types.Date
		prev       *types.Date
		today      types.Date
		wantFrom   string
		wantBasis  string
		wantCapped bool
	}{
		{"day after the last packet", d("2020-01-01"), dp("2026-06-30"), dp("2026-07-01"), today, "2026-07-01", BasisLastPacket, false},
		{"last packet wins over previous review", d("2020-01-01"), dp("2026-03-31"), dp("2026-07-01"), today, "2026-04-01", BasisLastPacket, false},
		{"previous review", d("2020-01-01"), nil, dp("2026-07-01"), today, "2026-07-01", BasisPreviousReview, false},
		{"previous review on the role start day", d("2026-07-01"), nil, dp("2026-07-01"), today, "2026-07-01", BasisPreviousReview, false},
		{"previous review before the role started", d("2026-09-15"), nil, dp("2026-07-01"), today, "2026-09-15", BasisRoleStart, false},
		{"role start within a year", d("2026-03-10"), nil, nil, today, "2026-03-10", BasisRoleStart, false},
		{"role start limited to a year back", d("2019-05-01"), nil, nil, today, "2025-12-04", BasisRoleStart, false},
		{"old last packet is capped at 24 months", d("2015-01-01"), dp("2022-01-31"), nil, today, "2024-12-04", BasisLastPacket, true},
		{"old previous review is capped", d("2015-01-01"), nil, dp("2023-01-01"), today, "2024-12-04", BasisPreviousReview, true},
		{"packet ending in the future starts today", d("2020-01-01"), dp("2027-02-01"), nil, today, "2026-12-04", BasisLastPacket, false},
		{"cap on a leap day still fits 24 months", d("2015-01-01"), dp("2020-01-01"), nil, d("2028-02-29"), "2026-03-01", BasisLastPacket, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := SuggestPeriod(tt.roleStart, tt.lastEnd, tt.prev, tt.today)
			if got.From.String() != tt.wantFrom || got.Basis != tt.wantBasis || got.Capped != tt.wantCapped {
				t.Errorf("got from=%s basis=%s capped=%v, want from=%s basis=%s capped=%v",
					got.From, got.Basis, got.Capped, tt.wantFrom, tt.wantBasis, tt.wantCapped)
			}
			// Whatever the inputs, the period to today must pass packet
			// validation: start on or before today, at most 24 months long.
			if got.From.After(tt.today.Time) {
				t.Errorf("from %s is after today %s", got.From, tt.today)
			}
			if addMonthsClamped(got.From.Time, maxPeriodMonths).Before(tt.today.Time) {
				t.Errorf("period %s to %s is longer than 24 months", got.From, tt.today)
			}
		})
	}
}

func TestAddMonthsClamped(t *testing.T) {
	tests := []struct {
		in     string
		months int
		want   string
	}{
		{"2026-01-31", 1, "2026-02-28"},
		{"2028-01-31", 1, "2028-02-29"},
		{"2026-12-04", -24, "2024-12-04"},
		{"2028-02-29", -24, "2026-02-28"},
		{"2026-03-31", -1, "2026-02-28"},
	}
	for _, tt := range tests {
		if got := addMonthsClamped(d(tt.in).Time, tt.months); got.Format("2006-01-02") != tt.want {
			t.Errorf("addMonthsClamped(%s, %d) = %s, want %s", tt.in, tt.months, got.Format("2006-01-02"), tt.want)
		}
	}
}
