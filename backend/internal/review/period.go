package review

import (
	"time"

	"github.com/trackmycareer/app/pkg/types"
)

// Prefill bases, matching the frontend's ReviewPrefillBasis.
const (
	BasisLastPacket     = "last_packet"
	BasisPreviousReview = "previous_review"
	BasisRoleStart      = "role_start"
)

// maxPeriodMonths matches packet.maxPeriodMonths: the longest period a packet
// may cover.
const maxPeriodMonths = 24

// Prefill is the suggested start of the review packet period. The end is
// always today, chosen by the client when the link is opened.
type Prefill struct {
	From   types.Date `json:"from"`
	Basis  string     `json:"basis"`
	Capped bool       `json:"capped"`
}

// SuggestPeriod picks where a review packet should start:
//  1. the day after the last packet for this role ended;
//  2. otherwise the previous review, if it fell within the role;
//  3. otherwise the role start, but no more than 12 months back.
//
// The result is then capped so that the period to today fits in 24 months,
// and never starts after today.
func SuggestPeriod(roleStart types.Date, lastPacketEnd, prevOcc *types.Date, today types.Date) Prefill {
	var p Prefill
	switch {
	case lastPacketEnd != nil && !lastPacketEnd.IsZero():
		p = Prefill{From: types.NewDate(lastPacketEnd.AddDate(0, 0, 1)), Basis: BasisLastPacket}
	case prevOcc != nil && !prevOcc.Before(roleStart.Time):
		p = Prefill{From: *prevOcc, Basis: BasisPreviousReview}
	default:
		from := roleStart.Time
		if yearAgo := addMonthsClamped(today.Time, -12); from.Before(yearAgo) {
			from = yearAgo
		}
		p = Prefill{From: types.NewDate(from), Basis: BasisRoleStart}
	}

	if p.From.After(today.Time) {
		p.From = today
	}

	// Move the start forward until today is within 24 months of it, using
	// the same clamped month arithmetic as packet validation.
	if addMonthsClamped(p.From.Time, maxPeriodMonths).Before(today.Time) {
		from := addMonthsClamped(today.Time, -maxPeriodMonths)
		for addMonthsClamped(from, maxPeriodMonths).Before(today.Time) {
			from = from.AddDate(0, 0, 1)
		}
		p.From = types.NewDate(from)
		p.Capped = true
	}
	return p
}

// addMonthsClamped adds months to d, clamping the day to the target month's
// last day (31 January plus one month is 28 or 29 February). Copied from the
// packet package, where it is unexported, so the two agree exactly.
func addMonthsClamped(d time.Time, months int) time.Time {
	first := time.Date(d.Year(), d.Month()+time.Month(months), 1, 0, 0, 0, 0, time.UTC)
	lastDay := first.AddDate(0, 1, -1).Day()
	day := d.Day()
	if day > lastDay {
		day = lastDay
	}
	return time.Date(first.Year(), first.Month(), day, 0, 0, 0, 0, time.UTC)
}
