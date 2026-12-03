package win

import (
	"time"

	"github.com/google/uuid"
	"github.com/trackmycareer/app/internal/tag"
	"github.com/trackmycareer/app/pkg/types"
)

type Win struct {
	ID          uuid.UUID  `json:"id"`
	UserID      uuid.UUID  `json:"-"`
	Title       string     `json:"title"`
	Description *string    `json:"description,omitempty"`
	OccurredOn  types.Date `json:"occurred_on"`
	Category    string     `json:"category"`
	Tags        []tag.Tag  `json:"tags"`
	JobID       *uuid.UUID `json:"job_id"`
	// Job is read only, filled from the linked role so lists can show it
	// without a second request.
	Job *JobSummary `json:"job"`
	// Saving fields are set only on cost_saving wins. SavingMinor is in minor
	// units (for example pennies).
	SavingMinor    *int64    `json:"saving_minor"`
	SavingCurrency *string   `json:"saving_currency"`
	SavingPeriod   *string   `json:"saving_period"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// JobSummary is the slice of a role shown alongside a win.
type JobSummary struct {
	ID      uuid.UUID `json:"id"`
	Title   string    `json:"title"`
	Company string    `json:"company"`
}

type ListParams struct {
	Search   string
	Category string
	TagID    string
	JobID    *uuid.UUID
	From     string
	To       string
	Limit    int
	Offset   int
}
