package types

import (
	"errors"
	"regexp"
	"time"
)

// ErrInvalidTimezone carries the message shown to the user for any rejected
// time zone name.
var ErrInvalidTimezone = errors.New("timezone must be a valid IANA time zone such as Europe/London")

const maxTimezoneLen = 64

// timezonePattern allows IANA names such as "Europe/London", "Etc/GMT+5" and
// "America/Argentina/Buenos_Aires". It rejects "..", absolute paths and
// anything else time.LoadLocation might read from disk.
var timezonePattern = regexp.MustCompile(`^[A-Za-z0-9_+\-]+(/[A-Za-z0-9_+\-]+)*$`)

// ValidateTimezone checks a time zone name from a client and loads it. "Local"
// is refused because it names the server's zone, not the user's; "UTC" is
// allowed.
func ValidateTimezone(name string) (*time.Location, error) {
	if name == "" || len(name) > maxTimezoneLen || name == "Local" || !timezonePattern.MatchString(name) {
		return nil, ErrInvalidTimezone
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return nil, ErrInvalidTimezone
	}
	return loc, nil
}

// LocationOrUTC loads a stored zone name, falling back to UTC when it is
// unset or no longer loads.
func LocationOrUTC(name *string) *time.Location {
	if name == nil {
		return time.UTC
	}
	loc, err := ValidateTimezone(*name)
	if err != nil {
		return time.UTC
	}
	return loc
}

// DateIn returns the calendar date of t in loc, as a Date at UTC midnight so
// that it compares and stores like any other Date.
func DateIn(t time.Time, loc *time.Location) Date {
	lt := t.In(loc)
	return Date{Time: time.Date(lt.Year(), lt.Month(), lt.Day(), 0, 0, 0, 0, time.UTC)}
}
