package job

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/google/uuid"

	"github.com/trackmycareer/app/pkg/types"
)

// maxReviewYearsAhead bounds the exact next review date.
const maxReviewYearsAhead = 3

// ValidationError carries a message that is safe to show the user (400).
type ValidationError struct{ msg string }

func (e *ValidationError) Error() string { return e.msg }

// NormaliseReview validates a review cycle from a request and returns it with
// months sorted and de-duplicated. A past next date is accepted (the UI warns
// about it and scheduling ignores it); one more than three years ahead is not.
func NormaliseReview(r Review, today time.Time) (Review, error) {
	if len(r.Months) > 12 {
		return Review{}, &ValidationError{"choose at most 12 review months"}
	}
	seen := make(map[int]bool, len(r.Months))
	months := make([]int, 0, len(r.Months))
	for _, m := range r.Months {
		if m < 1 || m > 12 {
			return Review{}, &ValidationError{"review months must be between 1 and 12"}
		}
		if !seen[m] {
			seen[m] = true
			months = append(months, m)
		}
	}
	sort.Ints(months)
	if r.Reminders && len(months) == 0 {
		return Review{}, &ValidationError{"choose at least one review month"}
	}

	out := Review{Reminders: r.Reminders, Months: months}
	if r.NextDate != nil && !r.NextDate.IsZero() {
		limit := today.UTC().AddDate(maxReviewYearsAhead, 0, 0)
		if r.NextDate.After(limit) {
			return Review{}, &ValidationError{"next review date must be within 3 years"}
		}
		d := types.NewDate(r.NextDate.UTC())
		out.NextDate = &d
	}
	return out, nil
}

var validEmploymentTypes = []string{
	"full_time", "part_time", "contract", "freelance", "internship",
	"education", "volunteer",
}

var validTransitionTypes = []string{
	"promotion", "lateral_move", "company_change", "first_role",
}

var validWorkModes = []string{
	"onsite", "hybrid", "remote",
}

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) List(ctx context.Context, userID uuid.UUID) ([]Job, error) {
	return s.repo.List(ctx, userID)
}

func (s *Service) GetByID(ctx context.Context, userID, jobID uuid.UUID) (Job, error) {
	return s.repo.GetByID(ctx, userID, jobID)
}

func (s *Service) Create(ctx context.Context, j *Job) error {
	if j.EmploymentType == "" {
		j.EmploymentType = "full_time"
	}
	if !isValidEmploymentType(j.EmploymentType) {
		return fmt.Errorf("invalid employment_type: %s", j.EmploymentType)
	}
	if j.TransitionType != nil && !isValidTransitionType(*j.TransitionType) {
		return fmt.Errorf("invalid transition_type: %s", *j.TransitionType)
	}
	if j.WorkMode == "" {
		j.WorkMode = "onsite"
	}
	if !isValidWorkMode(j.WorkMode) {
		return fmt.Errorf("invalid work_mode: %s", j.WorkMode)
	}
	if j.Review.Months == nil {
		j.Review.Months = []int{}
	}
	j.ID = uuid.New()
	return s.repo.Create(ctx, j)
}

func (s *Service) Update(ctx context.Context, j *Job) error {
	if j.EmploymentType != "" && !isValidEmploymentType(j.EmploymentType) {
		return fmt.Errorf("invalid employment_type: %s", j.EmploymentType)
	}
	if j.TransitionType != nil && !isValidTransitionType(*j.TransitionType) {
		return fmt.Errorf("invalid transition_type: %s", *j.TransitionType)
	}
	if j.WorkMode != "" && !isValidWorkMode(j.WorkMode) {
		return fmt.Errorf("invalid work_mode: %s", j.WorkMode)
	}
	return s.repo.Update(ctx, j)
}

// DismissReviewDiscovery hides the "set review months" prompt for a role.
func (s *Service) DismissReviewDiscovery(ctx context.Context, userID, jobID uuid.UUID) error {
	return s.repo.DismissReviewDiscovery(ctx, userID, jobID)
}

func (s *Service) Delete(ctx context.Context, userID, jobID uuid.UUID) error {
	return s.repo.Delete(ctx, userID, jobID)
}

func isValidEmploymentType(t string) bool {
	for _, v := range validEmploymentTypes {
		if v == t {
			return true
		}
	}
	return false
}

func isValidTransitionType(t string) bool {
	for _, v := range validTransitionTypes {
		if v == t {
			return true
		}
	}
	return false
}

func isValidWorkMode(t string) bool {
	for _, v := range validWorkModes {
		if v == t {
			return true
		}
	}
	return false
}
