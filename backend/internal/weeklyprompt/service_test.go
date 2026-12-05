package weeklyprompt

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/trackmycareer/app/internal/emailtoken"
	"github.com/trackmycareer/app/internal/review"
	"github.com/trackmycareer/app/internal/user"
	"github.com/trackmycareer/app/pkg/types"
)

// Friday 4 December 2026, 15:00 in London (GMT, so also 15:00 UTC).
var fridaySlot = time.Date(2026, 12, 4, 15, 0, 0, 0, time.UTC)

type harness struct {
	now    time.Time
	repo   *fakeRepo
	tokens *fakeTokens
	mail   *fakeMailer
	svc    *Service
	userID uuid.UUID
}

func newHarness(t *testing.T, emailEnabled bool) *harness {
	t.Helper()
	h := &harness{now: fridaySlot, tokens: newFakeTokens(), mail: &fakeMailer{}, userID: uuid.New()}
	clock := func() time.Time { return h.now }
	h.repo = newFakeRepo(clock)
	london := "Europe/London"
	h.repo.users[h.userID] = &user.User{
		ID: h.userID, Email: "sam@example.com", Name: "Sam", EmailVerified: true, Timezone: &london,
	}
	h.svc = newService(h.repo, h.repo, h.tokens, fakeReviews{}, h.mail, emailEnabled,
		"https://app.example/", "https://api.example/", clock)
	return h
}

// turnOn enables the prompt as if done on Monday of the slot's week.
func (h *harness) turnOn(weekday int, slot string) {
	enabledAt := time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)
	h.repo.prefs[h.userID] = &Preferences{Enabled: true, Weekday: weekday, Slot: slot, EnabledAt: &enabledAt}
}

func (h *harness) prefs() Preferences {
	p, _, _ := h.repo.Get(context.Background(), h.userID)
	return p
}

func (h *harness) sendRow() *sendRow {
	return h.repo.sends[sendKey(h.userID, types.NewDate(time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)))]
}

func TestGetDefaults(t *testing.T) {
	h := newHarness(t, true)
	got, err := h.svc.Get(context.Background(), h.userID, h.now)
	if err != nil {
		t.Fatal(err)
	}
	if got.Enabled || got.Status != StatusOff || got.Weekday != 5 || got.Slot != SlotAfternoon ||
		got.SlotTime != "15:00" || got.NextPromptAt != nil || !got.EmailAvailable || got.OfferEligible {
		t.Errorf("unexpected defaults %+v", got)
	}
	if got.Timezone == nil || *got.Timezone != "Europe/London" {
		t.Errorf("timezone = %v", got.Timezone)
	}
}

func TestGetOfferAndEmailAvailability(t *testing.T) {
	tests := []struct {
		name         string
		wins         int
		dismissed    bool
		enabled      bool
		verified     bool
		emailEnabled bool
		wantOffer    bool
		wantEmail    bool
	}{
		{"three wins earns the offer", 3, false, false, true, true, true, true},
		{"two wins does not", 2, false, false, true, true, false, true},
		{"dismissed offer stays away", 5, true, false, true, true, false, true},
		{"no offer once enabled", 5, false, true, true, true, false, true},
		{"unverified email", 0, false, false, false, true, false, false},
		{"no SMTP", 0, false, false, true, false, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t, tt.emailEnabled)
			h.repo.users[h.userID].EmailVerified = tt.verified
			for i := 0; i < tt.wins; i++ {
				h.repo.wins[h.userID] = append(h.repo.wins[h.userID], h.now.Add(-time.Duration(i+1)*time.Hour))
			}
			if tt.enabled {
				h.turnOn(5, SlotAfternoon)
			}
			if tt.dismissed {
				_ = h.repo.DismissOffer(context.Background(), h.userID)
			}
			got, err := h.svc.Get(context.Background(), h.userID, h.now)
			if err != nil {
				t.Fatal(err)
			}
			if got.OfferEligible != tt.wantOffer || got.EmailAvailable != tt.wantEmail {
				t.Errorf("offer=%v email=%v, want offer=%v email=%v", got.OfferEligible, got.EmailAvailable, tt.wantOffer, tt.wantEmail)
			}
		})
	}
}

func TestUpdate(t *testing.T) {
	on, off := true, false
	six, three, zero := 6, 3, 0
	morning, bad := SlotMorning, "night"
	paris, local, junk := "Europe/Paris", "Local", "../etc"

	tests := []struct {
		name       string
		noZone     bool
		startOn    bool
		paused     bool
		req        UpdateRequest
		wantErr    string
		wantStatus string
		wantZone   string
	}{
		{name: "turn on with stored zone", req: UpdateRequest{Enabled: &on}, wantStatus: StatusActive, wantZone: "Europe/London"},
		{name: "turn on without any zone", noZone: true, req: UpdateRequest{Enabled: &on}, wantErr: "timezone is required to turn on the weekly prompt"},
		{name: "turn on with zone in the request", noZone: true, req: UpdateRequest{Enabled: &on, Timezone: &paris}, wantStatus: StatusActive, wantZone: "Europe/Paris"},
		{name: "change zone while off", req: UpdateRequest{Timezone: &paris}, wantStatus: StatusOff, wantZone: "Europe/Paris"},
		{name: "weekday six", req: UpdateRequest{Weekday: &six}, wantErr: "weekday must be a number from 1 (Monday) to 5 (Friday)"},
		{name: "weekday zero", req: UpdateRequest{Weekday: &zero}, wantErr: "weekday must be a number from 1 (Monday) to 5 (Friday)"},
		{name: "unknown slot", req: UpdateRequest{Slot: &bad}, wantErr: "slot must be one of: morning, afternoon, evening"},
		{name: "local zone refused", req: UpdateRequest{Timezone: &local}, wantErr: types.ErrInvalidTimezone.Error()},
		{name: "path zone refused", req: UpdateRequest{Timezone: &junk}, wantErr: types.ErrInvalidTimezone.Error()},
		{name: "change day and slot while on", startOn: true, req: UpdateRequest{Weekday: &three, Slot: &morning}, wantStatus: StatusActive, wantZone: "Europe/London"},
		{name: "turning off clears a pause", startOn: true, paused: true, req: UpdateRequest{Enabled: &off}, wantStatus: StatusOff, wantZone: "Europe/London"},
		{name: "editing while paused keeps the pause", startOn: true, paused: true, req: UpdateRequest{Weekday: &three}, wantStatus: StatusPaused, wantZone: "Europe/London"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t, true)
			if tt.noZone {
				h.repo.users[h.userID].Timezone = nil
			}
			if tt.startOn {
				h.turnOn(5, SlotAfternoon)
				if tt.paused {
					at := h.now.Add(-time.Hour)
					h.repo.prefs[h.userID].PausedAt = &at
				}
			}
			got, err := h.svc.Update(context.Background(), h.userID, tt.req, h.now)
			if tt.wantErr != "" {
				var ve *ValidationError
				if !errors.As(err, &ve) || ve.Error() != tt.wantErr {
					t.Fatalf("err = %v, want validation error %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.Status != tt.wantStatus {
				t.Errorf("status = %s, want %s", got.Status, tt.wantStatus)
			}
			if got.Timezone == nil || *got.Timezone != tt.wantZone {
				t.Errorf("timezone = %v, want %s", got.Timezone, tt.wantZone)
			}
			if tt.req.Weekday != nil && got.Weekday != *tt.req.Weekday {
				t.Errorf("weekday = %d", got.Weekday)
			}
			if got.Status == StatusActive && got.NextPromptAt == nil {
				t.Error("active prompt needs next_prompt_at")
			}
		})
	}
}

func TestTurningOnResetsCounters(t *testing.T) {
	h := newHarness(t, true)
	h.repo.prefs[h.userID] = &Preferences{Weekday: 5, Slot: SlotAfternoon, UnansweredCount: 3}
	on := true
	if _, err := h.svc.Update(context.Background(), h.userID, UpdateRequest{Enabled: &on}, h.now); err != nil {
		t.Fatal(err)
	}
	p := h.prefs()
	if p.UnansweredCount != 0 || p.EnabledAt == nil || !p.EnabledAt.Equal(h.now) {
		t.Errorf("turning on should reset the counter and stamp enabled_at: %+v", p)
	}
}

func TestResume(t *testing.T) {
	h := newHarness(t, true)
	_, err := h.svc.Resume(context.Background(), h.userID, h.now)
	var ce *ConflictError
	if !errors.As(err, &ce) || ce.Error() != "the weekly prompt is off; turn it on instead" {
		t.Fatalf("resume while off: %v", err)
	}

	h.turnOn(5, SlotAfternoon)
	at := h.now.Add(-time.Hour)
	h.repo.prefs[h.userID].PausedAt = &at
	h.repo.prefs[h.userID].UnansweredCount = 4

	got, err := h.svc.Resume(context.Background(), h.userID, h.now)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != StatusActive || h.prefs().UnansweredCount != 0 {
		t.Errorf("status = %s, count = %d", got.Status, h.prefs().UnansweredCount)
	}

	enabledAt := *h.prefs().EnabledAt
	h.now = h.now.Add(time.Hour)
	if _, err := h.svc.Resume(context.Background(), h.userID, h.now); err != nil {
		t.Fatal(err)
	}
	if !h.prefs().EnabledAt.Equal(enabledAt) {
		t.Error("resuming an active prompt must change nothing")
	}
}

func TestSummaryCard(t *testing.T) {
	mondayWeek := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)

	tests := []struct {
		name          string
		now           time.Time
		on            bool
		paused        bool
		winThisWeek   bool
		dismissedWeek *types.Date
		wantShow      bool
		wantHidden    string
	}{
		{name: "chosen day, nothing logged", now: fridaySlot, on: true, wantShow: true},
		{name: "from midnight on the chosen day", now: time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC), on: true, wantShow: true},
		{name: "before the chosen day", now: time.Date(2026, 12, 3, 23, 59, 0, 0, time.UTC), on: true},
		{name: "weekend after the chosen day", now: time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC), on: true, wantShow: true},
		{name: "win this week hides it", now: fridaySlot, on: true, winThisWeek: true},
		{name: "off", now: fridaySlot},
		{name: "paused", now: fridaySlot, on: true, paused: true},
		{name: "dismissed this week", now: fridaySlot, on: true, dismissedWeek: ptr(types.NewDate(mondayWeek)), wantHidden: "2026-12-11"},
		{name: "dismissed last week", now: fridaySlot, on: true, dismissedWeek: ptr(types.NewDate(mondayWeek.AddDate(0, 0, -7))), wantShow: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t, true)
			if tt.on {
				h.turnOn(5, SlotAfternoon)
				if tt.paused {
					at := tt.now.Add(-time.Hour)
					h.repo.prefs[h.userID].PausedAt = &at
				}
				h.repo.prefs[h.userID].CardDismissedWeek = tt.dismissedWeek
			}
			// A win three weeks ago so the user has history.
			h.repo.wins[h.userID] = []time.Time{time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)}
			if tt.winThisWeek {
				h.repo.wins[h.userID] = append(h.repo.wins[h.userID], time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC))
			}

			got, err := h.svc.Summary(context.Background(), h.userID, tt.now)
			if err != nil {
				t.Fatal(err)
			}
			if got.Card.Show != tt.wantShow {
				t.Errorf("show = %v, want %v", got.Card.Show, tt.wantShow)
			}
			hidden := ""
			if got.Card.HiddenUntil != nil {
				hidden = got.Card.HiddenUntil.String()
			}
			if hidden != tt.wantHidden {
				t.Errorf("hidden_until = %q, want %q", hidden, tt.wantHidden)
			}
			if len(got.Weeks) != 8 || got.CurrentWeekStart.String() != "2026-11-30" || !got.HasAnyWins {
				t.Errorf("summary = %+v", got)
			}
			if got.LoggedThisWeek != tt.winThisWeek || len(got.Card.Questions) != 3 {
				t.Errorf("logged_this_week = %v, questions = %d", got.LoggedThisWeek, len(got.Card.Questions))
			}
		})
	}
}

func TestSummaryNoWins(t *testing.T) {
	h := newHarness(t, true)
	got, err := h.svc.Summary(context.Background(), h.userID, h.now)
	if err != nil {
		t.Fatal(err)
	}
	if got.HasAnyWins || got.WeeksLogged != 0 {
		t.Errorf("summary = %+v", got)
	}
}

func TestSummaryCountsOldWinsAsHistory(t *testing.T) {
	h := newHarness(t, true)
	h.repo.wins[h.userID] = []time.Time{time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)}
	got, err := h.svc.Summary(context.Background(), h.userID, h.now)
	if err != nil {
		t.Fatal(err)
	}
	if !got.HasAnyWins || got.WeeksLogged != 0 {
		t.Errorf("an old win should count as history but not as a logged week: %+v", got)
	}
}

func TestDismissCard(t *testing.T) {
	h := newHarness(t, true)
	h.turnOn(5, SlotAfternoon)
	until, err := h.svc.DismissCard(context.Background(), h.userID, h.now)
	if err != nil {
		t.Fatal(err)
	}
	if until.String() != "2026-12-11" || h.prefs().CardDismissedWeek.String() != "2026-11-30" {
		t.Errorf("until = %s, stored = %v", until, h.prefs().CardDismissedWeek)
	}
}

// ── Sweep ───────────────────────────────────────────────────────────────────

func TestSweepSendsPromptOnce(t *testing.T) {
	h := newHarness(t, true)
	h.turnOn(5, SlotAfternoon)
	h.repo.wins[h.userID] = []time.Time{time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)}

	h.svc.RunSweep(context.Background())
	h.now = h.now.Add(15 * time.Minute)
	h.svc.RunSweep(context.Background())

	if len(h.mail.prompts) != 1 {
		t.Fatalf("prompts sent = %d, want 1", len(h.mail.prompts))
	}
	row := h.sendRow()
	if row == nil || row.kind != kindPrompt || row.status != sendSent || row.sentAt == nil {
		t.Fatalf("send row = %+v", row)
	}
	if h.prefs().UnansweredCount != 1 {
		t.Errorf("unanswered = %d, want 1", h.prefs().UnansweredCount)
	}
	if len(h.tokens.byHash) != 1 {
		t.Errorf("tokens minted = %d, want 1", len(h.tokens.byHash))
	}

	d := h.mail.prompts[0]
	if len(d.Questions) != 3 || !strings.HasPrefix(d.Questions[0].URL, "https://app.example/wins?") ||
		!strings.Contains(d.Questions[0].URL, "new=1") {
		t.Errorf("questions = %+v", d.Questions)
	}
	if !d.ShowWeeks || d.WeeksLogged != 1 || d.Weeks[7] {
		t.Errorf("weeks = %+v logged=%d", d.Weeks, d.WeeksLogged)
	}
	if d.ScheduleLine != "Fridays at 15:00, Europe/London" || d.SettingsURL != "https://app.example/profile#reminders" {
		t.Errorf("schedule = %q settings = %q", d.ScheduleLine, d.SettingsURL)
	}
	if !strings.HasPrefix(d.UnsubscribePageURL, "https://app.example/unsubscribe/") {
		t.Errorf("unsubscribe page = %q", d.UnsubscribePageURL)
	}
	token := strings.TrimPrefix(d.UnsubscribePageURL, "https://app.example/unsubscribe/")
	if !emailtoken.WellFormed(token) {
		t.Errorf("token in the email is not well formed: %q", token)
	}
	if d.OneClickURL != "https://api.example/api/v1/email-actions/"+token+"/unsubscribe" {
		t.Errorf("one-click = %q", d.OneClickURL)
	}
}

func TestSweepSkipRules(t *testing.T) {
	tests := []struct {
		name         string
		emailEnabled bool
		verified     bool
		noZone       bool
		now          time.Time
		winThisWeek  bool
		wantSkipRow  bool
	}{
		{name: "no SMTP", emailEnabled: false, verified: true, now: fridaySlot},
		{name: "unverified", emailEnabled: true, verified: false, now: fridaySlot},
		{name: "no zone", emailEnabled: true, verified: true, noZone: true, now: fridaySlot},
		{name: "not the chosen day", emailEnabled: true, verified: true, now: fridaySlot.AddDate(0, 0, -1)},
		{name: "before the slot", emailEnabled: true, verified: true, now: fridaySlot.Add(-time.Minute)},
		{name: "missed day is not caught up", emailEnabled: true, verified: true, now: fridaySlot.AddDate(0, 0, 1)},
		{name: "win since monday", emailEnabled: true, verified: true, now: fridaySlot, winThisWeek: true, wantSkipRow: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t, tt.emailEnabled)
			h.now = tt.now
			h.repo.users[h.userID].EmailVerified = tt.verified
			if tt.noZone {
				h.repo.users[h.userID].Timezone = nil
			}
			h.turnOn(5, SlotAfternoon)
			h.repo.prefs[h.userID].UnansweredCount = 2
			if tt.winThisWeek {
				h.repo.wins[h.userID] = []time.Time{time.Date(2026, 11, 30, 8, 0, 0, 0, time.UTC)}
			}

			h.svc.RunSweep(context.Background())

			if len(h.mail.prompts)+len(h.mail.paused) != 0 {
				t.Fatal("no email expected")
			}
			row := h.sendRow()
			if tt.wantSkipRow {
				if row == nil || row.kind != kindSkipped || row.status != sendSkipped {
					t.Fatalf("want a skipped row, got %+v", row)
				}
				if h.prefs().UnansweredCount != 0 {
					t.Error("a skipped week resets the unanswered count")
				}
				return
			}
			if row != nil {
				t.Fatalf("no row expected, got %+v", row)
			}
			if h.prefs().UnansweredCount != 2 {
				t.Error("unanswered count should be untouched")
			}
		})
	}
}

func TestSweepAutoPause(t *testing.T) {
	tests := []struct {
		name          string
		winAfterLast  bool
		wantPaused    bool
		wantPrompts   int
		wantPauses    int
		wantUnanswerd int
	}{
		{name: "four unanswered prompts pause", wantPaused: true, wantPauses: 1, wantUnanswerd: 4},
		{name: "a win after the last prompt answers it", winAfterLast: true, wantPrompts: 1, wantUnanswerd: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t, true)
			h.turnOn(5, SlotAfternoon)
			h.repo.prefs[h.userID].UnansweredCount = pauseAfter
			lastSent := time.Date(2026, 11, 27, 15, 0, 0, 0, time.UTC)
			h.repo.sends[sendKey(h.userID, types.NewDate(time.Date(2026, 11, 23, 0, 0, 0, 0, time.UTC)))] =
				&sendRow{id: uuid.New(), kind: kindPrompt, status: sendSent, attempts: 1, sentAt: &lastSent}
			if tt.winAfterLast {
				// Saturday of last week: after the prompt, before this Monday.
				h.repo.wins[h.userID] = []time.Time{time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC)}
			}

			h.svc.RunSweep(context.Background())

			p := h.prefs()
			if (p.PausedAt != nil) != tt.wantPaused {
				t.Errorf("paused = %v, want %v", p.PausedAt != nil, tt.wantPaused)
			}
			if len(h.mail.prompts) != tt.wantPrompts || len(h.mail.paused) != tt.wantPauses {
				t.Errorf("prompts = %d pauses = %d", len(h.mail.prompts), len(h.mail.paused))
			}
			if p.UnansweredCount != tt.wantUnanswerd {
				t.Errorf("unanswered = %d, want %d", p.UnansweredCount, tt.wantUnanswerd)
			}
			if tt.wantPauses == 1 {
				if row := h.sendRow(); row == nil || row.kind != kindPauseNotice || row.status != sendSent {
					t.Errorf("send row = %+v", row)
				}
				if !strings.HasPrefix(h.mail.paused[0].ResumePageURL, "https://app.example/resume/") {
					t.Errorf("resume URL = %q", h.mail.paused[0].ResumePageURL)
				}
				// A paused user drops out of the sweep.
				h.now = h.now.AddDate(0, 0, 7)
				h.svc.RunSweep(context.Background())
				if len(h.mail.prompts)+len(h.mail.paused) != 1 {
					t.Error("a paused user must not be emailed again")
				}
			}
		})
	}
}

func TestSweepRetriesAFailedSendOnce(t *testing.T) {
	h := newHarness(t, true)
	h.turnOn(5, SlotAfternoon)
	h.mail.fail = true

	h.svc.RunSweep(context.Background())
	if row := h.sendRow(); row == nil || row.status != sendFailed || row.attempts != 1 {
		t.Fatalf("after first failure: %+v", h.sendRow())
	}
	if h.prefs().UnansweredCount != 0 {
		t.Error("a failed send must not count as unanswered")
	}

	h.now = h.now.Add(15 * time.Minute)
	h.svc.RunSweep(context.Background())
	if row := h.sendRow(); row.status != sendFailed || row.attempts != 2 {
		t.Fatalf("after retry: %+v", row)
	}

	h.mail.fail = false
	h.now = h.now.Add(15 * time.Minute)
	h.svc.RunSweep(context.Background())
	if len(h.mail.prompts) != 0 {
		t.Error("no third attempt: at most one retry")
	}
}

func TestSweepNeverRetriesAStuckClaim(t *testing.T) {
	h := newHarness(t, true)
	h.turnOn(5, SlotAfternoon)
	// The process died between claiming and sending.
	h.repo.sends[sendKey(h.userID, types.NewDate(time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)))] =
		&sendRow{id: uuid.New(), kind: kindPrompt, status: sendClaimed, attempts: 1}

	h.svc.RunSweep(context.Background())
	if len(h.mail.prompts) != 0 {
		t.Error("a row left at claimed must not be resent")
	}
}

func TestSweepComingUp(t *testing.T) {
	h := newHarness(t, true)
	h.turnOn(5, SlotAfternoon)
	jobID := uuid.New()
	occ, _ := types.ParseDate("2027-01-01")
	h.svc.reviews = fakeReviews{up: review.Upcoming{Upcoming: []review.UpcomingReview{
		{JobID: jobID, Company: "Old Co", Label: "March review", InWindow: false, PacketPath: "/packets/new?x=1"},
		{JobID: jobID, Company: "Ledgerline", Label: "January review", ReviewDate: occ, DaysUntil: 28,
			InWindow: true, PacketPath: "/packets/new?basis=previous_review&from=2026-07-01"},
	}}}
	expiry, _ := types.ParseDate("2026-12-28")
	h.repo.certs[h.userID] = &CertDue{ID: uuid.New(), Name: "AWS Solutions Architect Associate", ExpiryDate: expiry}

	h.svc.RunSweep(context.Background())

	if len(h.mail.prompts) != 1 {
		t.Fatal("expected a prompt")
	}
	items := h.mail.prompts[0].ComingUp
	if len(items) != 2 {
		t.Fatalf("coming up = %+v", items)
	}
	if items[0].Text != "Your January review at Ledgerline is in 4 weeks, on 1 January 2027." ||
		items[0].URL != "https://app.example/packets/new?basis=previous_review&from=2026-07-01" {
		t.Errorf("review item = %+v", items[0])
	}
	if items[1].Text != "AWS Solutions Architect Associate expires on 28 December 2026, in 24 days." {
		t.Errorf("cert item = %+v", items[1])
	}
}

func TestSweepComingUpSurvivesReviewError(t *testing.T) {
	h := newHarness(t, true)
	h.turnOn(5, SlotAfternoon)
	h.svc.reviews = fakeReviews{err: errors.New("db down")}

	h.svc.RunSweep(context.Background())
	if len(h.mail.prompts) != 1 || len(h.mail.prompts[0].ComingUp) != 0 {
		t.Fatalf("prompt should still go out without Coming up: %+v", h.mail.prompts)
	}
}

func TestOneClickHeadersNeedHTTPS(t *testing.T) {
	h := newHarness(t, true)
	clock := func() time.Time { return h.now }
	h.svc = newService(h.repo, h.repo, h.tokens, fakeReviews{}, h.mail, true,
		"https://app.example", "http://localhost:8080", clock)
	h.turnOn(5, SlotAfternoon)

	h.svc.RunSweep(context.Background())
	if len(h.mail.prompts) != 1 || h.mail.prompts[0].OneClickURL != "" {
		t.Fatalf("an http API origin must leave out the one-click URL: %+v", h.mail.prompts)
	}
}

// ── Email actions ───────────────────────────────────────────────────────────

func TestEmailActionTokens(t *testing.T) {
	tests := []struct {
		name  string
		token func(h *harness) string
	}{
		{"malformed", func(*harness) string { return "short" }},
		{"unknown", func(*harness) string { tok, _, _ := emailtoken.Generate(); return tok }},
		{"expired", func(h *harness) string {
			return h.tokens.issue(h.userID, emailtoken.PurposeWeeklyPrompt, h.now.Add(-time.Second))
		}},
		{"other purpose", func(h *harness) string { return h.tokens.issue(h.userID, "calendar_feed", h.now.Add(time.Hour)) }},
		{"deleted account", func(h *harness) string {
			return h.tokens.issue(uuid.New(), emailtoken.PurposeWeeklyPrompt, h.now.Add(time.Hour))
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t, true)
			tok := tt.token(h)
			if _, err := h.svc.EmailStatus(context.Background(), tok); !errors.Is(err, ErrInvalidLink) {
				t.Errorf("status: %v, want ErrInvalidLink", err)
			}
			if _, err := h.svc.ApplyEmailAction(context.Background(), tok, ActionTurnOff); !errors.Is(err, ErrInvalidLink) {
				t.Errorf("act: %v, want ErrInvalidLink", err)
			}
		})
	}
}

func TestEmailActions(t *testing.T) {
	tests := []struct {
		name        string
		startOn     bool
		startPaused bool
		noZone      bool
		action      string
		wantErr     string
		wantEnabled bool
		wantPaused  bool
	}{
		{name: "turn off", startOn: true, action: ActionTurnOff},
		{name: "turn off twice is fine", action: ActionTurnOff},
		{name: "undo turns it back on", action: ActionTurnOn, wantEnabled: true},
		{name: "turn on needs a zone", noZone: true, action: ActionTurnOn, wantErr: "conflict"},
		{name: "resume lifts a pause", startOn: true, startPaused: true, action: ActionResume, wantEnabled: true},
		{name: "resume needs a zone", startOn: true, startPaused: true, noZone: true, action: ActionResume, wantErr: "conflict", wantEnabled: true, wantPaused: true},
		{name: "pause undoes a resume", startOn: true, action: ActionPause, wantEnabled: true, wantPaused: true},
		{name: "pause while off does nothing", action: ActionPause},
		{name: "unknown action", startOn: true, action: "delete_account", wantErr: "validation", wantEnabled: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t, true)
			if tt.noZone {
				h.repo.users[h.userID].Timezone = nil
			}
			if tt.startOn {
				h.turnOn(5, SlotAfternoon)
				if tt.startPaused {
					at := h.now.Add(-time.Hour)
					h.repo.prefs[h.userID].PausedAt = &at
				}
			} else {
				h.repo.prefs[h.userID] = &Preferences{Weekday: 5, Slot: SlotAfternoon}
			}
			tok := h.tokens.issue(h.userID, emailtoken.PurposeWeeklyPrompt, h.now.Add(time.Hour))

			got, err := h.svc.ApplyEmailAction(context.Background(), tok, tt.action)
			switch tt.wantErr {
			case "conflict":
				var ce *ConflictError
				if !errors.As(err, &ce) {
					t.Fatalf("err = %v, want conflict", err)
				}
			case "validation":
				var ve *ValidationError
				if !errors.As(err, &ve) {
					t.Fatalf("err = %v, want validation", err)
				}
			default:
				if err != nil {
					t.Fatal(err)
				}
				if got.Purpose != emailtoken.PurposeWeeklyPrompt || got.WeeklyPrompt.Enabled != tt.wantEnabled {
					t.Errorf("response = %+v", got)
				}
				if h.tokens.touched != 1 {
					t.Error("a successful action records last_used_at")
				}
			}
			p := h.prefs()
			if p.Enabled != tt.wantEnabled || (p.PausedAt != nil) != tt.wantPaused {
				t.Errorf("stored enabled=%v paused=%v, want enabled=%v paused=%v",
					p.Enabled, p.PausedAt != nil, tt.wantEnabled, tt.wantPaused)
			}
		})
	}
}

func TestEmailStatusNeverMutates(t *testing.T) {
	h := newHarness(t, true)
	h.turnOn(5, SlotAfternoon)
	before := h.prefs()
	tok := h.tokens.issue(h.userID, emailtoken.PurposeWeeklyPrompt, h.now.Add(time.Hour))

	got, err := h.svc.EmailStatus(context.Background(), tok)
	if err != nil {
		t.Fatal(err)
	}
	if !got.WeeklyPrompt.Enabled || got.WeeklyPrompt.NextPromptAt == nil || got.WeeklyPrompt.SlotTime != "15:00" {
		t.Errorf("status = %+v", got)
	}
	after := h.prefs()
	if before.Enabled != after.Enabled || h.tokens.touched != 0 {
		t.Error("GET must not change anything, not even last_used_at")
	}
}
