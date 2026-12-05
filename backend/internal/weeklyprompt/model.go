// Package weeklyprompt sends an opt-in weekly email asking the user to log a
// win, shows the matching dashboard card, and handles the token links in
// those emails (turn off, undo, resume) without a session.
package weeklyprompt

import (
	"time"

	"github.com/google/uuid"

	"github.com/trackmycareer/app/pkg/types"
)

const (
	StatusOff    = "off"
	StatusActive = "active"
	StatusPaused = "paused"

	SlotMorning   = "morning"
	SlotAfternoon = "afternoon"
	SlotEvening   = "evening"

	defaultWeekday = 5 // Friday
	defaultSlot    = SlotAfternoon

	// pauseAfter consecutive unanswered prompts, the next due prompt is
	// replaced by the auto pause email.
	pauseAfter = 4

	// offerMinWins is how many wins a user needs before the wins list offers
	// the weekly prompt.
	offerMinWins = 3
)

// Send kinds and statuses, matching the CHECKs on weekly_prompt_sends.
const (
	kindPrompt      = "prompt"
	kindPauseNotice = "pause_notice"
	kindSkipped     = "skipped"

	sendClaimed = "claimed"
	sendSent    = "sent"
	sendFailed  = "failed"
	sendSkipped = "skipped"
)

// slotHour maps a slot to its local start hour. None of these hours fall in a
// daylight saving gap anywhere.
var slotHour = map[string]int{SlotMorning: 9, SlotAfternoon: 15, SlotEvening: 19}

// Preferences is the stored weekly_prompt_preferences row.
type Preferences struct {
	Enabled           bool
	Weekday           int
	Slot              string
	EnabledAt         *time.Time
	PausedAt          *time.Time
	UnansweredCount   int
	CardDismissedWeek *types.Date
	OfferDismissedAt  *time.Time
}

// DefaultPreferences is the state of a user with no stored row: off.
func DefaultPreferences() Preferences {
	return Preferences{Weekday: defaultWeekday, Slot: defaultSlot}
}

func (p Preferences) status() string {
	switch {
	case !p.Enabled:
		return StatusOff
	case p.PausedAt != nil:
		return StatusPaused
	default:
		return StatusActive
	}
}

// WeeklyPrompt is the settings object returned to the signed in user.
type WeeklyPrompt struct {
	Enabled        bool       `json:"enabled"`
	Status         string     `json:"status"`
	Weekday        int        `json:"weekday"`
	Slot           string     `json:"slot"`
	SlotTime       string     `json:"slot_time"`
	Timezone       *string    `json:"timezone"`
	PausedAt       *time.Time `json:"paused_at"`
	EmailAvailable bool       `json:"email_available"`
	// NextPromptAt is null unless the prompt is active.
	NextPromptAt  *time.Time `json:"next_prompt_at"`
	OfferEligible bool       `json:"offer_eligible"`
}

// UpdateRequest is a partial update; nil means unchanged.
type UpdateRequest struct {
	Enabled  *bool   `json:"enabled"`
	Weekday  *int    `json:"weekday"`
	Slot     *string `json:"slot"`
	Timezone *string `json:"timezone"`
}

// Week is one cell of the eight week row.
type Week struct {
	WeekStart types.Date `json:"week_start"`
	Logged    bool       `json:"logged"`
}

// Question is a prompt question and the win category it opens quick add with.
type Question struct {
	Text     string `json:"text"`
	Category string `json:"category"`
}

// Card is the dashboard card state.
type Card struct {
	Show        bool        `json:"show"`
	HiddenUntil *types.Date `json:"hidden_until"`
	Questions   []Question  `json:"questions"`
}

// Summary feeds the dashboard card.
type Summary struct {
	Timezone         *string    `json:"timezone"`
	CurrentWeekStart types.Date `json:"current_week_start"`
	Weeks            []Week     `json:"weeks"`
	WeeksLogged      int        `json:"weeks_logged"`
	HasAnyWins       bool       `json:"has_any_wins"`
	LoggedThisWeek   bool       `json:"logged_this_week"`
	Card             Card       `json:"card"`
}

// PromptState is the token page's view of the prompt. It holds nothing that
// identifies the account.
type PromptState struct {
	Enabled      bool       `json:"enabled"`
	Paused       bool       `json:"paused"`
	Weekday      int        `json:"weekday"`
	Slot         string     `json:"slot"`
	SlotTime     string     `json:"slot_time"`
	Timezone     *string    `json:"timezone"`
	NextPromptAt *time.Time `json:"next_prompt_at"`
}

// EmailActionStatus is the GET and POST /email-actions/:token response.
type EmailActionStatus struct {
	Purpose      string      `json:"purpose"`
	WeeklyPrompt PromptState `json:"weekly_prompt"`
}

// Email actions a token can take.
const (
	ActionTurnOff = "turn_off"
	ActionTurnOn  = "turn_on"
	ActionResume  = "resume"
	ActionPause   = "pause"
)

// ActiveUser is a row from the sweep: a user with the prompt on and not
// paused.
type ActiveUser struct {
	UserID        uuid.UUID
	Email         string
	Name          string
	EmailVerified bool
	Timezone      *string
	Prefs         Preferences
}

// CertDue is the certificate shown under "Coming up".
type CertDue struct {
	ID         uuid.UUID
	Name       string
	ExpiryDate types.Date
}
