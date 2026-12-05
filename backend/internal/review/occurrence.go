// Package review schedules performance review reminders for current roles and
// works out the review packet period to suggest for each one.
package review

import (
	"time"

	"github.com/trackmycareer/app/pkg/types"
)

// Every date in this package is a types.Date at UTC midnight, so comparisons
// and day counts are exact.

func firstOfMonth(year int, month time.Month) time.Time {
	return time.Date(year, month, 1, 0, 0, 0, 0, time.UTC)
}

func monthSet(months []int) map[time.Month]bool {
	set := make(map[time.Month]bool, len(months))
	for _, m := range months {
		if m >= 1 && m <= 12 {
			set[time.Month(m)] = true
		}
	}
	return set
}

// NextOccurrence returns the next review on or after today. An exact date on
// or after today wins, even over an earlier month occurrence: it overrides the
// month for the next review only. Otherwise the result is the earliest first
// of a chosen month on or after today. ok is false when there is nothing to
// schedule.
//
// A past exact date needs no special handling: the month it fell in has its
// first day before the exact date, so that month is already behind today.
func NextOccurrence(months []int, nextDate *types.Date, today types.Date) (types.Date, bool, bool) {
	if nextDate != nil && !nextDate.IsZero() && !nextDate.Before(today.Time) {
		return *nextDate, true, true
	}
	set := monthSet(months)
	if len(set) == 0 {
		return types.Date{}, false, false
	}
	for i := 0; i <= 12; i++ {
		candidate := firstOfMonth(today.Year(), today.Month()+time.Month(i))
		if candidate.Before(today.Time) {
			continue
		}
		if set[candidate.Month()] {
			return types.NewDate(candidate), false, true
		}
	}
	return types.Date{}, false, false
}

// PreviousOccurrence returns the latest first of a chosen month strictly
// before the given date.
func PreviousOccurrence(months []int, before types.Date) (types.Date, bool) {
	set := monthSet(months)
	if len(set) == 0 {
		return types.Date{}, false
	}
	for i := 0; i <= 12; i++ {
		candidate := firstOfMonth(before.Year(), before.Month()-time.Month(i))
		if !candidate.Before(before.Time) {
			continue
		}
		if set[candidate.Month()] {
			return types.NewDate(candidate), true
		}
	}
	return types.Date{}, false
}

// ReminderFrom is the first day the reminder for a review at occ may fire.
func ReminderFrom(occ types.Date, leadWeeks int) types.Date {
	return types.NewDate(occ.AddDate(0, 0, -7*leadWeeks))
}

// daysBetween counts whole days from a to b (negative when b is before a).
func daysBetween(a, b types.Date) int {
	return int(b.Sub(a.Time).Hours() / 24)
}
