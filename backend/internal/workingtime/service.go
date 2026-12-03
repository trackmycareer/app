package workingtime

import (
	"context"
	"errors"
	"fmt"
	"math"

	"github.com/google/uuid"
)

// The messages below match the client side validation in WorkingTimeDialog.tsx
// word for word, because the dialog shows a 400 message verbatim.
const (
	msgDaysRequired  = "Enter the number of working days a year."
	msgHoursRequired = "Enter the number of working hours a year."
	msgWeeksRequired = "Enter the number of paid weeks a year."
	msgDaysRange     = "Enter a whole number of days between 1 and 366."
	msgHoursRange    = "Enter hours between 1 and 8,784, with no more than one decimal place."
	msgWeeksRange    = "Enter a whole number of weeks between 1 and 53."
)

const (
	maxDays  = 366
	maxHours = 8784
	maxWeeks = 53
)

// ValidationError carries a message fit to show to the user as it is.
type ValidationError struct {
	Message string
}

func (e *ValidationError) Error() string { return e.Message }

// Input is the body of a PUT. Fields are pointers so a missing field can be told
// apart from zero, and floats so a fractional day count gets the same message as
// the client rather than a JSON decoding error.
type Input struct {
	DaysPerYear  *float64 `json:"days_per_year"`
	HoursPerYear *float64 `json:"hours_per_year"`
	WeeksPerYear *float64 `json:"weeks_per_year"`
}

type repo interface {
	Get(ctx context.Context, userID uuid.UUID) (WorkingTime, error)
	Upsert(ctx context.Context, userID uuid.UUID, wt WorkingTime) (WorkingTime, error)
}

type Service struct {
	repo repo
}

func NewService(r repo) *Service {
	return &Service{repo: r}
}

// Get returns the user's saved working time, or the defaults if they have never
// saved one. No row is written for the defaults.
func (s *Service) Get(ctx context.Context, userID uuid.UUID) (WorkingTime, error) {
	wt, err := s.repo.Get(ctx, userID)
	if errors.Is(err, ErrNotFound) {
		return Defaults, nil
	}
	if err != nil {
		return WorkingTime{}, fmt.Errorf("getting working time: %w", err)
	}
	return wt, nil
}

// Update validates and replaces all three values.
func (s *Service) Update(ctx context.Context, userID uuid.UUID, in Input) (WorkingTime, error) {
	wt, err := validate(in)
	if err != nil {
		return WorkingTime{}, err
	}
	saved, err := s.repo.Upsert(ctx, userID, wt)
	if err != nil {
		return WorkingTime{}, fmt.Errorf("updating working time: %w", err)
	}
	return saved, nil
}

// validate checks days, hours then weeks, the dialog's field order, and reports
// the first problem only.
func validate(in Input) (WorkingTime, error) {
	if in.DaysPerYear == nil {
		return WorkingTime{}, &ValidationError{msgDaysRequired}
	}
	if !isWholeInRange(*in.DaysPerYear, maxDays) {
		return WorkingTime{}, &ValidationError{msgDaysRange}
	}
	if in.HoursPerYear == nil {
		return WorkingTime{}, &ValidationError{msgHoursRequired}
	}
	if !isValidHours(*in.HoursPerYear) {
		return WorkingTime{}, &ValidationError{msgHoursRange}
	}
	if in.WeeksPerYear == nil {
		return WorkingTime{}, &ValidationError{msgWeeksRequired}
	}
	if !isWholeInRange(*in.WeeksPerYear, maxWeeks) {
		return WorkingTime{}, &ValidationError{msgWeeksRange}
	}

	return WorkingTime{
		DaysPerYear:  int(*in.DaysPerYear),
		HoursPerYear: tenthsToHours(hoursToTenths(*in.HoursPerYear)),
		WeeksPerYear: int(*in.WeeksPerYear),
	}, nil
}

func isWholeInRange(v float64, upper float64) bool {
	return v >= 1 && v <= upper && v == math.Trunc(v)
}

// isValidHours allows at most one decimal place. The tolerance absorbs binary
// floating point error (1950.1 * 10 is not exactly 19501) without letting a
// genuine second decimal such as 1462.55 through.
func isValidHours(v float64) bool {
	if v < 1 || v > maxHours {
		return false
	}
	scaled := v * 10
	return math.Abs(scaled-math.Round(scaled)) < 1e-9
}
