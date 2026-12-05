package weeklyprompt

import (
	"fmt"
	"time"

	"github.com/trackmycareer/app/pkg/types"
)

// All boundary maths happens here, in Go, with the user's zone. The database
// only ever receives the resulting instants, so Go's and Postgres's time zone
// data can never disagree.

// localWeekStart returns 00:00 on the local ISO Monday of the week holding t.
func localWeekStart(t time.Time, loc *time.Location) time.Time {
	lt := t.In(loc)
	offset := (int(lt.Weekday()) + 6) % 7 // Monday 0 ... Sunday 6
	return time.Date(lt.Year(), lt.Month(), lt.Day()-offset, 0, 0, 0, 0, loc)
}

// addLocalDays moves a local midnight by whole calendar days, staying at
// local midnight across daylight saving changes.
func addLocalDays(t time.Time, days int) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day()+days, 0, 0, 0, 0, t.Location())
}

// slotStart is the local slot time on the chosen weekday of the week starting
// at weekStart (1 = Monday).
func slotStart(weekStart time.Time, weekday int, slot string) time.Time {
	return time.Date(weekStart.Year(), weekStart.Month(), weekStart.Day()+weekday-1,
		slotHour[slot], 0, 0, 0, weekStart.Location())
}

// isDue reports whether a prompt is due now and for which week. It is due
// from the slot start until the end of that local day, so a restart during
// the day still sends but a whole missed day skips the week. A prompt turned
// on (or resumed) after this week's slot waits for next week.
func isDue(now time.Time, loc *time.Location, p Preferences) (bool, time.Time) {
	weekStart := localWeekStart(now, loc)
	start := slotStart(weekStart, p.Weekday, p.Slot)
	dayEnd := addLocalDays(time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, loc), 1)
	if now.Before(start) || !now.Before(dayEnd) {
		return false, weekStart
	}
	if p.EnabledAt != nil && !p.EnabledAt.Before(start) {
		return false, weekStart
	}
	return true, weekStart
}

// nextPromptAt is the next slot strictly after now. It ignores the skip rule.
func nextPromptAt(now time.Time, loc *time.Location, weekday int, slot string) time.Time {
	weekStart := localWeekStart(now, loc)
	next := slotStart(weekStart, weekday, slot)
	if !next.After(now) {
		next = slotStart(addLocalDays(weekStart, 7), weekday, slot)
	}
	return next
}

// weekDate turns a local midnight into a Date (UTC midnight) for storage and
// JSON.
func weekDate(t time.Time) types.Date {
	return types.NewDate(time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC))
}

// slotTime renders a slot's local start as "15:00".
func slotTime(slot string) string {
	return fmt.Sprintf("%02d:00", slotHour[slot])
}

// eightWeeks buckets win creation times into the eight local ISO weeks ending
// with the current one, oldest first.
func eightWeeks(currentWeekStart time.Time, created []time.Time, loc *time.Location) ([]Week, int) {
	logged := make(map[string]bool, len(created))
	for _, t := range created {
		logged[weekDate(localWeekStart(t, loc)).String()] = true
	}
	weeks := make([]Week, 0, 8)
	count := 0
	for i := 7; i >= 0; i-- {
		d := weekDate(addLocalDays(currentWeekStart, -7*i))
		w := Week{WeekStart: d, Logged: logged[d.String()]}
		if w.Logged {
			count++
		}
		weeks = append(weeks, w)
	}
	return weeks, count
}

var weekdayPlural = map[int]string{
	1: "Mondays", 2: "Tuesdays", 3: "Wednesdays", 4: "Thursdays", 5: "Fridays", 6: "Saturdays", 7: "Sundays",
}

// scheduleLine reads "Fridays at 15:00, Europe/London".
func scheduleLine(weekday int, slot, tz string) string {
	return fmt.Sprintf("%s at %s, %s", weekdayPlural[weekday], slotTime(slot), tz)
}
