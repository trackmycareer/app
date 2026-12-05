package review

import (
	"fmt"
	"math"

	"github.com/trackmycareer/app/pkg/types"
)

// RelativePhrase describes how far away a review is: "today", "tomorrow",
// "in 9 days" (under two weeks) or "in 4 weeks" (rounded).
func RelativePhrase(days int) string {
	switch {
	case days <= 0:
		return "today"
	case days == 1:
		return "tomorrow"
	case days < 14:
		return fmt.Sprintf("in %d days", days)
	default:
		return fmt.Sprintf("in %d weeks", int(math.Round(float64(days)/7)))
	}
}

// MonthLabel names a review by its month: "January review".
func MonthLabel(d types.Date) string {
	return d.Month().String() + " review"
}

// BritishDate formats a date as "1 January 2027".
func BritishDate(d types.Date) string {
	return d.Format("2 January 2006")
}
