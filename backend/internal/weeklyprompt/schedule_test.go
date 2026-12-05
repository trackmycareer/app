package weeklyprompt

import (
	"testing"
	"time"
)

func mustLoad(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatalf("loading %s: %v", name, err)
	}
	return loc
}

func TestLocalWeekStart(t *testing.T) {
	tests := []struct {
		name string
		zone string
		at   time.Time
		want string // local date of the Monday
	}{
		{"friday afternoon", "Europe/London", time.Date(2026, 12, 4, 15, 0, 0, 0, time.UTC), "2026-11-30"},
		{"monday midnight is that monday", "Europe/London", time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC), "2026-11-30"},
		{"sunday night is the previous monday", "Europe/London", time.Date(2026, 12, 6, 23, 59, 0, 0, time.UTC), "2026-11-30"},
		{"utc sunday is monday in auckland", "Pacific/Auckland", time.Date(2026, 12, 6, 23, 30, 0, 0, time.UTC), "2026-12-07"},
		{"utc monday is sunday in los angeles", "America/Los_Angeles", time.Date(2026, 12, 7, 3, 0, 0, 0, time.UTC), "2026-11-30"},
		{"across the year", "UTC", time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC), "2026-12-28"},
		{"week after the clocks go forward", "Europe/London", time.Date(2027, 3, 29, 12, 0, 0, 0, time.UTC), "2027-03-29"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			loc := mustLoad(t, tt.zone)
			got := localWeekStart(tt.at, loc)
			if got.Format("2006-01-02") != tt.want || got.Hour() != 0 || got.Minute() != 0 || got.Location() != loc {
				t.Errorf("got %v, want local midnight on %s", got, tt.want)
			}
			if got.Weekday() != time.Monday {
				t.Errorf("got a %s", got.Weekday())
			}
		})
	}
}

func TestIsDue(t *testing.T) {
	london := "Europe/London"
	thursday := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	fridayLate := time.Date(2026, 12, 4, 15, 5, 0, 0, time.UTC)

	tests := []struct {
		name      string
		zone      string
		weekday   int
		slot      string
		enabledAt *time.Time
		now       time.Time
		want      bool
	}{
		{"one minute before the slot", london, 5, SlotAfternoon, &thursday, time.Date(2026, 12, 4, 14, 59, 0, 0, time.UTC), false},
		{"at the slot", london, 5, SlotAfternoon, &thursday, time.Date(2026, 12, 4, 15, 0, 0, 0, time.UTC), true},
		{"late evening catch up", london, 5, SlotAfternoon, &thursday, time.Date(2026, 12, 4, 23, 59, 0, 0, time.UTC), true},
		{"next day is skipped", london, 5, SlotAfternoon, &thursday, time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC), false},
		{"wrong weekday", london, 4, SlotAfternoon, &thursday, time.Date(2026, 12, 4, 15, 0, 0, 0, time.UTC), false},
		{"turned on after the slot", london, 5, SlotAfternoon, &fridayLate, time.Date(2026, 12, 4, 15, 15, 0, 0, time.UTC), false},
		{"turned on exactly at the slot", london, 5, SlotAfternoon, ptr(time.Date(2026, 12, 4, 15, 0, 0, 0, time.UTC)), time.Date(2026, 12, 4, 15, 15, 0, 0, time.UTC), false},
		{"no enabled_at is treated as long ago", london, 5, SlotAfternoon, nil, time.Date(2026, 12, 4, 15, 0, 0, 0, time.UTC), true},
		{"morning slot", london, 1, SlotMorning, &thursday, time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC), true},
		{"evening slot not yet", london, 5, SlotEvening, &thursday, time.Date(2026, 12, 4, 18, 59, 0, 0, time.UTC), false},
		// Kathmandu is UTC+5:45, so 15:00 local is 09:15 UTC: a 15 minute tick
		// sends on time, an hourly one would be 45 minutes late.
		{"quarter hour zone before", "Asia/Kathmandu", 5, SlotAfternoon, &thursday, time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC), false},
		{"quarter hour zone at", "Asia/Kathmandu", 5, SlotAfternoon, &thursday, time.Date(2026, 12, 4, 9, 15, 0, 0, time.UTC), true},
		// Monday 29 March 2027 is the first weekday of British Summer Time.
		{"after the clocks go forward", london, 1, SlotMorning, &thursday, time.Date(2027, 3, 29, 8, 0, 0, 0, time.UTC), true},
		{"before the slot in summer time", london, 1, SlotMorning, &thursday, time.Date(2027, 3, 29, 7, 59, 0, 0, time.UTC), false},
		// Friday in Auckland starts while it is still Thursday in UTC.
		{"zone ahead of utc", "Pacific/Auckland", 5, SlotMorning, &thursday, time.Date(2026, 12, 3, 20, 0, 0, 0, time.UTC), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := Preferences{Enabled: true, Weekday: tt.weekday, Slot: tt.slot, EnabledAt: tt.enabledAt}
			got, _ := isDue(tt.now, mustLoad(t, tt.zone), p)
			if got != tt.want {
				t.Errorf("isDue = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestNextPromptAt(t *testing.T) {
	tests := []struct {
		name    string
		zone    string
		weekday int
		slot    string
		now     time.Time
		want    time.Time
	}{
		{"later today", "Europe/London", 5, SlotAfternoon, time.Date(2026, 12, 4, 14, 0, 0, 0, time.UTC), time.Date(2026, 12, 4, 15, 0, 0, 0, time.UTC)},
		{"exactly now moves a week", "Europe/London", 5, SlotAfternoon, time.Date(2026, 12, 4, 15, 0, 0, 0, time.UTC), time.Date(2026, 12, 11, 15, 0, 0, 0, time.UTC)},
		{"saturday", "Europe/London", 5, SlotAfternoon, time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC), time.Date(2026, 12, 11, 15, 0, 0, 0, time.UTC)},
		{"monday morning from sunday", "Europe/London", 1, SlotMorning, time.Date(2026, 12, 6, 20, 0, 0, 0, time.UTC), time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)},
		{"across the clocks going forward", "Europe/London", 5, SlotAfternoon, time.Date(2027, 3, 26, 16, 0, 0, 0, time.UTC), time.Date(2027, 4, 2, 14, 0, 0, 0, time.UTC)},
		{"kathmandu", "Asia/Kathmandu", 5, SlotAfternoon, time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC), time.Date(2026, 12, 4, 9, 15, 0, 0, time.UTC)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := nextPromptAt(tt.now, mustLoad(t, tt.zone), tt.weekday, tt.slot)
			if !got.Equal(tt.want) {
				t.Errorf("got %v, want %v", got.UTC(), tt.want)
			}
		})
	}
}

func TestEightWeeks(t *testing.T) {
	loc := mustLoad(t, "Pacific/Auckland")
	current := localWeekStart(time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC), loc) // Mon 30 Nov NZ

	created := []time.Time{
		// Sunday 29 Nov 12:30 UTC is Monday 30 Nov 01:30 in Auckland: this week.
		time.Date(2026, 11, 29, 12, 30, 0, 0, time.UTC),
		// Two wins in one week count once.
		time.Date(2026, 11, 18, 0, 0, 0, 0, time.UTC),
		time.Date(2026, 11, 19, 0, 0, 0, 0, time.UTC),
		// Older than eight weeks: ignored.
		time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC),
	}
	weeks, logged := eightWeeks(current, created, loc)
	if len(weeks) != 8 {
		t.Fatalf("got %d weeks", len(weeks))
	}
	if weeks[0].WeekStart.String() != "2026-10-12" || weeks[7].WeekStart.String() != "2026-11-30" {
		t.Errorf("weeks run %s to %s", weeks[0].WeekStart, weeks[7].WeekStart)
	}
	if logged != 2 || !weeks[7].Logged || !weeks[5].Logged {
		t.Errorf("logged = %d, weeks = %+v", logged, weeks)
	}
}

func TestScheduleLineAndSlotTime(t *testing.T) {
	if got := scheduleLine(5, SlotAfternoon, "Europe/London"); got != "Fridays at 15:00, Europe/London" {
		t.Errorf("scheduleLine = %q", got)
	}
	for slot, want := range map[string]string{SlotMorning: "09:00", SlotAfternoon: "15:00", SlotEvening: "19:00"} {
		if got := slotTime(slot); got != want {
			t.Errorf("slotTime(%s) = %s, want %s", slot, got, want)
		}
	}
}

func ptr[T any](v T) *T { return &v }
