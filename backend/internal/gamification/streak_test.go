package gamification

import (
	"testing"
	"time"

	"github.com/trackmycareer/app/pkg/types"
)

func date(t *testing.T, s string) types.Date {
	t.Helper()
	d, err := types.ParseDate(s)
	if err != nil {
		t.Fatalf("parsing %q: %v", s, err)
	}
	return d
}

func datePtr(t *testing.T, s string) *types.Date {
	t.Helper()
	if s == "" {
		return nil
	}
	d := date(t, s)
	return &d
}

func instant(t *testing.T, s string) time.Time {
	t.Helper()
	ts, err := time.Parse("2006-01-02 15:04", s)
	if err != nil {
		t.Fatalf("parsing %q: %v", s, err)
	}
	return ts
}

func dateString(d *types.Date) string {
	if d == nil {
		return "nil"
	}
	return d.String()
}

func zonePtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

type stateSpec struct {
	cur, longest     int
	last, freezeUsed string
}

func (s stateSpec) build(t *testing.T) streakState {
	t.Helper()
	return streakState{
		Current:    s.cur,
		Longest:    s.longest,
		LastActive: datePtr(t, s.last),
		FreezeUsed: datePtr(t, s.freezeUsed),
	}
}

func assertState(t *testing.T, got streakState, want stateSpec) {
	t.Helper()
	if got.Current != want.cur || got.Longest != want.longest ||
		dateString(got.LastActive) != dateString(datePtr(t, want.last)) ||
		dateString(got.FreezeUsed) != dateString(datePtr(t, want.freezeUsed)) {
		t.Errorf("got (%d, %d, %s, %s), want (%d, %d, %s, %s)",
			got.Current, got.Longest, dateString(got.LastActive), dateString(got.FreezeUsed),
			want.cur, want.longest, dateString(datePtr(t, want.last)), dateString(datePtr(t, want.freezeUsed)))
	}
}

// TestAdvanceStreak is the table from section 5.4 of the round 1 plan. 2026-12-04
// is a Friday in ISO week 49; 2026-12-28 to 2027-01-03 is ISO 2026-W53.
func TestAdvanceStreak(t *testing.T) {
	tests := []struct {
		num      int
		name     string
		zone     string
		before   stateSpec
		activity string // UTC instant
		after    stateSpec
	}{
		{1, "first activity", "UTC", stateSpec{0, 0, "", ""}, "2026-12-04 09:00", stateSpec{1, 1, "2026-12-04", ""}},
		{2, "same day", "UTC", stateSpec{3, 5, "2026-12-04", ""}, "2026-12-04 20:00", stateSpec{3, 5, "2026-12-04", ""}},
		{3, "consecutive", "UTC", stateSpec{3, 5, "2026-12-03", ""}, "2026-12-04 09:00", stateSpec{4, 5, "2026-12-04", ""}},
		{4, "new longest", "UTC", stateSpec{5, 5, "2026-12-03", ""}, "2026-12-04 09:00", stateSpec{6, 6, "2026-12-04", ""}},
		{5, "one missed day, freeze free", "UTC", stateSpec{3, 5, "2026-12-02", ""}, "2026-12-04 09:00", stateSpec{4, 5, "2026-12-04", "2026-12-03"}},
		{6, "freeze already spent in W49", "UTC", stateSpec{3, 5, "2026-12-02", "2026-12-01"}, "2026-12-04 09:00", stateSpec{1, 5, "2026-12-04", "2026-12-01"}},
		{7, "freeze spent in W48, new week", "UTC", stateSpec{3, 5, "2026-12-02", "2026-11-27"}, "2026-12-04 09:00", stateSpec{4, 5, "2026-12-04", "2026-12-03"}},
		{8, "two missed days in one ISO week", "UTC", stateSpec{3, 5, "2026-12-01", ""}, "2026-12-04 09:00", stateSpec{1, 5, "2026-12-04", ""}},
		{9, "Sun W49 and Mon W50 missed, one freeze each week", "UTC", stateSpec{3, 5, "2026-12-05", ""}, "2026-12-08 09:00", stateSpec{4, 5, "2026-12-08", "2026-12-07"}},
		{10, "as 9, but W49 freeze spent", "UTC", stateSpec{3, 5, "2026-12-05", "2026-12-02"}, "2026-12-08 09:00", stateSpec{1, 5, "2026-12-08", "2026-12-02"}},
		{11, "three missed days", "UTC", stateSpec{3, 5, "2026-11-30", ""}, "2026-12-04 09:00", stateSpec{1, 5, "2026-12-04", ""}},
		{12, "missed day in the same ISO week as the freeze, across the calendar year", "UTC", stateSpec{3, 5, "2026-12-30", "2026-12-29"}, "2027-01-01 09:00", stateSpec{1, 5, "2027-01-01", "2026-12-29"}},
		{13, "missed Mon 2027-01-04 is in 2027-W01, freeze free", "UTC", stateSpec{3, 5, "2027-01-03", "2026-12-29"}, "2027-01-05 09:00", stateSpec{4, 5, "2027-01-05", "2027-01-04"}},
		{14, "local midnight passed; UTC would say same day", "Pacific/Auckland", stateSpec{2, 2, "2026-12-04", ""}, "2026-12-04 12:00", stateSpec{3, 3, "2026-12-05", ""}},
		{15, "UTC would wrongly increment", "America/Los_Angeles", stateSpec{2, 2, "2026-12-04", ""}, "2026-12-05 03:00", stateSpec{2, 2, "2026-12-04", ""}},
		{16, "zone moved west, date before last active", "America/Los_Angeles", stateSpec{2, 2, "2026-12-05", ""}, "2026-12-05 03:00", stateSpec{2, 2, "2026-12-05", ""}},
		{17, "null zone falls back to UTC", "", stateSpec{1, 1, "2026-12-03", ""}, "2026-12-04 23:30", stateSpec{2, 2, "2026-12-04", ""}},
		{18, "daylight saving: local date is the 29th, the 28th is frozen", "Europe/London", stateSpec{2, 4, "2027-03-27", ""}, "2027-03-28 23:30", stateSpec{3, 4, "2027-03-29", "2027-03-28"}},
		{19, "longest kept after a reset", "UTC", stateSpec{10, 12, "2026-11-20", ""}, "2026-12-04 09:00", stateSpec{1, 12, "2026-12-04", ""}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			loc := resolveLocation(zonePtr(tt.zone))
			if tt.zone != "" && loc.String() != tt.zone {
				t.Fatalf("case %d: zone %q did not load (got %q)", tt.num, tt.zone, loc)
			}
			day := localDay(instant(t, tt.activity), loc)
			got := advanceStreak(tt.before.build(t), day)
			assertState(t, got, tt.after)
		})
	}
}

func TestAdvanceStreakUnchangedKeepsPointers(t *testing.T) {
	// updateStreak skips the write when advanceStreak returns an equal state,
	// so a no-op must hand back the very same pointers.
	before := stateSpec{3, 5, "2026-12-04", "2026-12-01"}.build(t)
	tests := []struct {
		name string
		day  string
	}{
		{"same day", "2026-12-04"},
		{"earlier day", "2026-12-02"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := advanceStreak(before, date(t, tt.day)); got != before {
				t.Errorf("state changed: %+v", got)
			}
		})
	}
}

func TestEffectiveStreak(t *testing.T) {
	tests := []struct {
		name       string
		today      string
		last       string
		freezeUsed string
		want       int
	}{
		{"active today", "2026-12-04", "2026-12-04", "", 7},
		{"active yesterday", "2026-12-04", "2026-12-03", "", 7},
		{"one missed day is coverable", "2026-12-04", "2026-12-02", "", 7},
		{"missed day in a week whose freeze is spent", "2026-12-04", "2026-12-02", "2026-12-01", 0},
		{"Sun W49 and Mon W50 coverable", "2026-12-08", "2026-12-05", "", 7},
		{"Sat and Sun both in W49", "2026-12-08", "2026-12-04", "", 0},
		{"never active", "2026-12-04", "", "", 0},
		{"long gap", "2026-12-04", "2026-11-01", "", 0},
		{"today before last active after a westward zone change", "2026-12-03", "2026-12-04", "", 7},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := stateSpec{7, 9, tt.last, tt.freezeUsed}.build(t)
			if got := effectiveStreak(s, date(t, tt.today)); got != tt.want {
				t.Errorf("effectiveStreak = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestFreezeAvailable(t *testing.T) {
	tests := []struct {
		name       string
		today      string
		last       string
		freezeUsed string
		want       bool
	}{
		{"no streak yet", "2026-12-04", "", "", true},
		{"active today, nothing spent", "2026-12-04", "2026-12-04", "", true},
		{"spent earlier this ISO week", "2026-12-04", "2026-12-04", "2026-12-01", false},
		{"spent last ISO week", "2026-12-04", "2026-12-04", "2026-11-27", true},
		{"pending gap this week will need it", "2026-12-04", "2026-12-02", "", false},
		{"pending gap in last week only", "2026-12-07", "2026-12-05", "", true},
		{"pending gaps in both weeks", "2026-12-08", "2026-12-05", "", false},
		{"streak already broken leaves the freeze unspent", "2026-12-04", "2026-11-20", "", true},
		{"spent in 2026-W53 seen from 2027-01-01", "2027-01-01", "2027-01-01", "2026-12-29", false},
		{"spent in 2026-W53 seen from 2027-01-04", "2027-01-04", "2027-01-04", "2026-12-29", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := stateSpec{3, 3, tt.last, tt.freezeUsed}.build(t)
			if got := freezeAvailable(s, date(t, tt.today)); got != tt.want {
				t.Errorf("freezeAvailable = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestLocalDay(t *testing.T) {
	tests := []struct {
		name string
		at   string
		zone string
		want string
	}{
		{"UTC", "2026-12-04 23:59", "UTC", "2026-12-04"},
		{"nil location means UTC", "2026-12-04 23:59", "", "2026-12-04"},
		{"east of UTC rolls forward", "2026-12-04 12:00", "Pacific/Auckland", "2026-12-05"},
		{"west of UTC rolls back", "2026-12-05 03:00", "America/Los_Angeles", "2026-12-04"},
		{"after the spring change", "2027-03-28 23:30", "Europe/London", "2027-03-29"},
		{"before the spring change", "2027-03-28 00:30", "Europe/London", "2027-03-28"},
		{"half-hour zone", "2026-12-04 18:45", "Asia/Kolkata", "2026-12-05"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var loc *time.Location
			if tt.zone != "" {
				loc = resolveLocation(&tt.zone)
			}
			got := localDay(instant(t, tt.at), loc)
			if got.String() != tt.want {
				t.Errorf("localDay = %s, want %s", got, tt.want)
			}
			if got.Location() != time.UTC || got.Hour() != 0 {
				t.Errorf("localDay should be UTC midnight, got %v", got.Time)
			}
		})
	}
}

func TestResolveLocation(t *testing.T) {
	tests := []struct {
		name string
		tz   *string
		want string
	}{
		{"nil", nil, "UTC"},
		{"empty", zonePtr(""), "UTC"},
		{"valid", zonePtr("Europe/London"), "Europe/London"},
		{"explicit UTC", zonePtr("UTC"), "UTC"},
		{"unknown", zonePtr("Mars/Olympus_Mons"), "UTC"},
		{"path traversal", zonePtr("../../etc/passwd"), "UTC"},
		{"Local is refused", zonePtr("Local"), "UTC"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := resolveLocation(tt.tz).String(); got != tt.want {
				t.Errorf("resolveLocation = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRecomputeStreak(t *testing.T) {
	tests := []struct {
		name        string
		zone        string
		stored      UserStreak
		wins        []string
		wantCurrent int
		wantLongest int
		wantLast    string
		wantFreeze  string
	}{
		{
			name:        "no wins clears the streak but keeps the record",
			zone:        "UTC",
			stored:      UserStreak{CurrentStreak: 9, LongestStreak: 9, LastActiveOn: nil},
			wantCurrent: 0, wantLongest: 9,
		},
		{
			name:   "stored longest from non-win activity is kept",
			zone:   "UTC",
			stored: UserStreak{CurrentStreak: 9, LongestStreak: 12},
			wins:   []string{"2026-12-01 09:00", "2026-12-02 09:00", "2026-12-02 18:00", "2026-12-04 09:00"},
			// 12-03 is frozen (W49), so the streak runs to 3.
			wantCurrent: 3, wantLongest: 12, wantLast: "2026-12-04", wantFreeze: "2026-12-03",
		},
		{
			name:        "replayed longest beats a lower stored value",
			zone:        "UTC",
			stored:      UserStreak{CurrentStreak: 1, LongestStreak: 1},
			wins:        []string{"2026-11-02 09:00", "2026-11-03 09:00", "2026-11-04 09:00", "2026-11-20 09:00"},
			wantCurrent: 1, wantLongest: 3, wantLast: "2026-11-20",
		},
		{
			name:   "replay uses the user's zone",
			zone:   "America/Los_Angeles",
			stored: UserStreak{},
			// In UTC these are 12-04 and 12-06; in Los Angeles 12-04 and 12-05.
			wins:        []string{"2026-12-04 20:00", "2026-12-06 03:00"},
			wantCurrent: 2, wantLongest: 2, wantLast: "2026-12-05",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var times []time.Time
			for _, w := range tt.wins {
				times = append(times, instant(t, w))
			}
			st := tt.stored
			st.RulesVersion = 1
			recomputeStreak(&st, times, resolveLocation(&tt.zone))

			if st.RulesVersion != streakRulesVersion {
				t.Errorf("rules version = %d, want %d", st.RulesVersion, streakRulesVersion)
			}
			if st.CurrentStreak != tt.wantCurrent || st.LongestStreak != tt.wantLongest {
				t.Errorf("got (%d, %d), want (%d, %d)", st.CurrentStreak, st.LongestStreak, tt.wantCurrent, tt.wantLongest)
			}
			if dateString(st.LastActiveOn) != dateString(datePtr(t, tt.wantLast)) {
				t.Errorf("last active = %s, want %s", dateString(st.LastActiveOn), tt.wantLast)
			}
			if dateString(st.FreezeUsedAt) != dateString(datePtr(t, tt.wantFreeze)) {
				t.Errorf("freeze used = %s, want %s", dateString(st.FreezeUsedAt), tt.wantFreeze)
			}
		})
	}
}
