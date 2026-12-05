package gamification

import (
	"time"

	"github.com/trackmycareer/app/pkg/types"
)

// streakRulesVersion is the rules_version written by the current streak
// rules: local days, wins only, one freeze per ISO week. Rows with a lower
// version are replayed from the user's wins before they are used.
const streakRulesVersion = 2

// streakActions lists the activity actions that count towards a streak.
// Other actions still earn points and badges; they just cannot keep a streak
// alive, because several of them fire on every save of a form.
var streakActions = map[string]bool{
	"win_created": true,
}

// streakState is the part of a user_streaks row the streak rules work on.
type streakState struct {
	Current, Longest       int
	LastActive, FreezeUsed *types.Date
}

func stateOf(st *UserStreak) streakState {
	return streakState{
		Current:    st.CurrentStreak,
		Longest:    st.LongestStreak,
		LastActive: st.LastActiveOn,
		FreezeUsed: st.FreezeUsedAt,
	}
}

func (s streakState) applyTo(st *UserStreak) {
	st.CurrentStreak = s.Current
	st.LongestStreak = s.Longest
	st.LastActiveOn = s.LastActive
	st.FreezeUsedAt = s.FreezeUsed
}

// advanceStreak applies one day of qualifying activity to the state.
//
// A day before the last active day (the user moved their zone westward) or on
// the same day changes nothing. A gap of missed days keeps the streak only if
// every missed day can be frozen; frozen days do not add to the length.
func advanceStreak(s streakState, day types.Date) streakState {
	day = civil(day)

	if s.LastActive == nil {
		s.Current = 1
		s.LastActive = &day
		s.Longest = max(s.Longest, s.Current)
		return s
	}

	last := civil(*s.LastActive)
	if !day.After(last.Time) {
		return s
	}

	if covered, latest := coverGap(s.FreezeUsed, last, day); covered {
		s.Current++
		if latest != nil {
			s.FreezeUsed = latest
		}
	} else {
		s.Current = 1
	}

	s.LastActive = &day
	s.Longest = max(s.Longest, s.Current)
	return s
}

// effectiveStreak is the streak to show on a read. It is the stored length
// while the streak can still continue today, and 0 once a missed day can no
// longer be frozen, so a streak never goes stale between wins.
func effectiveStreak(s streakState, today types.Date) int {
	if s.LastActive == nil {
		return 0
	}
	last := civil(*s.LastActive)
	today = civil(today)
	if !today.After(last.Time) {
		return s.Current
	}
	if covered, _ := coverGap(s.FreezeUsed, last, today); covered {
		return s.Current
	}
	return 0
}

// freezeAvailable reports whether the freeze for the ISO week containing day
// is still unspent. A freeze already used in that week, or one that a pending
// gap in the live streak will need, makes it unavailable.
func freezeAvailable(s streakState, day types.Date) bool {
	day = civil(day)
	week := isoWeekKey(day)

	if s.FreezeUsed != nil && isoWeekKey(civil(*s.FreezeUsed)) == week {
		return false
	}
	if s.LastActive == nil {
		return true
	}

	last := civil(*s.LastActive)
	covered, _ := coverGap(s.FreezeUsed, last, day)
	if !covered {
		// The streak is already broken, so the next win starts afresh and
		// leaves this week's freeze untouched.
		return true
	}
	for d := addDays(last, 1); d.Before(day.Time); d = addDays(d, 1) {
		if isoWeekKey(d) == week {
			return false
		}
	}
	return true
}

// coverGap reports whether every missed day strictly between last and day
// can be frozen: at most one per ISO week, and none in the week whose freeze
// is already spent. It returns the latest frozen day, or nil when nothing was
// missed.
func coverGap(freezeUsed *types.Date, last, day types.Date) (bool, *types.Date) {
	spent := map[int]bool{}
	if freezeUsed != nil {
		spent[isoWeekKey(civil(*freezeUsed))] = true
	}

	var latest *types.Date
	// Three consecutive missed days always put two in one ISO week, so this
	// loop gives up by the third day whatever the size of the gap.
	for d := addDays(last, 1); d.Before(day.Time); d = addDays(d, 1) {
		week := isoWeekKey(d)
		if spent[week] {
			return false, nil
		}
		spent[week] = true
		covered := d
		latest = &covered
	}
	return true, latest
}

// localDay returns the calendar date of t in loc, stored at UTC midnight so it
// compares equal to dates scanned from Postgres. types.Today is not used
// because it truncates in the server's own zone.
func localDay(t time.Time, loc *time.Location) types.Date {
	if loc == nil {
		loc = time.UTC
	}
	y, m, d := t.In(loc).Date()
	return types.NewDate(time.Date(y, m, d, 0, 0, 0, 0, time.UTC))
}

// resolveLocation turns a stored users.timezone value into a location. A null,
// empty or unloadable name means UTC. "Local" is refused because it would
// silently follow the server's own zone.
func resolveLocation(tz *string) *time.Location {
	if tz == nil || *tz == "" || *tz == "Local" {
		return time.UTC
	}
	loc, err := time.LoadLocation(*tz)
	if err != nil {
		return time.UTC
	}
	return loc
}

// civil normalises a date to midnight UTC on the same calendar date, whatever
// location it was scanned or built in.
func civil(d types.Date) types.Date {
	y, m, dd := d.Date()
	return types.NewDate(time.Date(y, m, dd, 0, 0, 0, 0, time.UTC))
}

func addDays(d types.Date, n int) types.Date {
	return types.NewDate(d.AddDate(0, 0, n))
}

func isoWeekKey(d types.Date) int {
	y, w := d.ISOWeek()
	return y*100 + w
}
