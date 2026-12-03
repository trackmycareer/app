package workingtime

import "math"

// WorkingTime is a user's working pattern, used by the compensation chart to
// turn day, hour and week rates into yearly figures. HoursPerYear may carry one
// decimal place (for example 1462.5).
type WorkingTime struct {
	DaysPerYear  int     `json:"days_per_year"`
	HoursPerYear float64 `json:"hours_per_year"`
	WeeksPerYear int     `json:"weeks_per_year"`
}

// Defaults are the UK full time figures returned to users who have never saved
// their own: 260 days, 1950 hours (37.5 a week) and 52 weeks.
var Defaults = WorkingTime{DaysPerYear: 260, HoursPerYear: 1950, WeeksPerYear: 52}

// Hours are persisted as whole tenths so a value like 1462.5 is stored exactly.
func hoursToTenths(hours float64) int {
	return int(math.Round(hours * 10))
}

func tenthsToHours(tenths int) float64 {
	return float64(tenths) / 10
}
