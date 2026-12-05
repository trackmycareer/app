package job

import (
	"time"

	"github.com/google/uuid"

	"github.com/trackmycareer/app/pkg/types"
)

type Job struct {
	ID               uuid.UUID   `json:"id"`
	UserID           uuid.UUID   `json:"-"`
	Company          string      `json:"company"`
	Title            string      `json:"title"`
	StartDate        types.Date  `json:"start_date"`
	EndDate          *types.Date `json:"end_date"` // always sent, null for a current role
	EmploymentType   string      `json:"employment_type"`
	TransitionType   *string     `json:"transition_type,omitempty"`
	Location         *string     `json:"location,omitempty"`
	WorkMode         string      `json:"work_mode"`
	Responsibilities *string     `json:"responsibilities,omitempty"`
	Notes            *string     `json:"notes,omitempty"`
	SortOrder        int         `json:"sort_order"`
	Review           Review      `json:"review"`
	// ReviewDiscoveryDismissed is true once the user said "Not now" to the
	// prompt to set review months for this role.
	ReviewDiscoveryDismissed bool      `json:"review_discovery_dismissed"`
	CreatedAt                time.Time `json:"created_at"`
	UpdatedAt                time.Time `json:"updated_at"`
}

// Review is a role's performance review cycle: the months reviews happen in,
// plus an optional exact date that overrides the month for the next
// occurrence only. Reminders are only sent while the role is current.
type Review struct {
	Reminders bool `json:"reminders"`
	// Months are 1 to 12, sorted and without duplicates. Never nil, so the
	// JSON is always an array.
	Months   []int       `json:"months"`
	NextDate *types.Date `json:"next_date"`
}

// EmptyReview is the state of a role with no review cycle set.
func EmptyReview() Review {
	return Review{Months: []int{}}
}
