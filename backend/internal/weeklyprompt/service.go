package weeklyprompt

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/trackmycareer/app/internal/emailtoken"
	"github.com/trackmycareer/app/internal/mailer"
	"github.com/trackmycareer/app/internal/review"
	"github.com/trackmycareer/app/internal/user"
	"github.com/trackmycareer/app/pkg/types"
)

// ErrInvalidLink is the one answer for every unusable email link: malformed,
// unknown, expired, for another purpose, or for a deleted account. Handlers
// show it as invalidLinkMessage.
var ErrInvalidLink = errors.New("invalid email action link")

// ValidationError carries a message that is safe to show the user (400).
type ValidationError struct{ msg string }

func (e *ValidationError) Error() string { return e.msg }

// ConflictError is a request that cannot apply in the current state (409).
type ConflictError struct{ msg string }

func (e *ConflictError) Error() string { return e.msg }

// certWindowDays is how far ahead the prompt looks for an expiring certificate.
const certWindowDays = 30

// store is what the service needs from the database. *Repository satisfies it.
type store interface {
	Get(ctx context.Context, userID uuid.UUID) (Preferences, bool, error)
	SaveSettings(ctx context.Context, userID uuid.UUID, enabled bool, weekday int, slot string) error
	Activate(ctx context.Context, userID uuid.UUID) error
	TurnOff(ctx context.Context, userID uuid.UUID) error
	Pause(ctx context.Context, userID uuid.UUID, at time.Time) error
	SetUnanswered(ctx context.Context, userID uuid.UUID, n int) error
	IncrementUnanswered(ctx context.Context, userID uuid.UUID) error
	DismissCard(ctx context.Context, userID uuid.UUID, week types.Date) error
	DismissOffer(ctx context.Context, userID uuid.UUID) error
	ListActive(ctx context.Context) ([]ActiveUser, error)
	ClaimSend(ctx context.Context, userID uuid.UUID, weekStart types.Date, kind, status string) (uuid.UUID, bool, error)
	RetryFailedSend(ctx context.Context, userID uuid.UUID, weekStart types.Date) (uuid.UUID, string, bool, error)
	MarkSend(ctx context.Context, id uuid.UUID, status string) error
	LastSentPrompt(ctx context.Context, userID uuid.UUID) (*time.Time, error)
	WinCreatedSince(ctx context.Context, userID uuid.UUID, since time.Time) (bool, error)
	WinCreatedTimes(ctx context.Context, userID uuid.UUID, since time.Time) ([]time.Time, error)
	WinCountUpTo(ctx context.Context, userID uuid.UUID, limit int) (int, error)
	CertExpiringSoon(ctx context.Context, userID uuid.UUID, today types.Date, days int) (*CertDue, error)
}

// userStore is the slice of user.Repository the service uses.
type userStore interface {
	GetByID(ctx context.Context, id uuid.UUID) (user.User, error)
	SetTimezone(ctx context.Context, id uuid.UUID, tz string, onlyIfUnset bool) (string, bool, error)
}

// tokenStore is the slice of emailtoken.Repository the service uses.
type tokenStore interface {
	Create(ctx context.Context, userID uuid.UUID, purpose string, hash []byte, expiresAt time.Time) error
	Lookup(ctx context.Context, hash []byte, now time.Time) (uuid.UUID, string, error)
	Touch(ctx context.Context, hash []byte) error
}

// upcomingReviews supplies the review shown under "Coming up".
type upcomingReviews interface {
	Upcoming(ctx context.Context, userID uuid.UUID, now time.Time) (review.Upcoming, error)
}

type promptMailer interface {
	SendWeeklyPrompt(to, name string, data mailer.WeeklyPromptData) error
	SendWeeklyPromptPaused(to, name string, data mailer.WeeklyPromptPausedData) error
}

type Service struct {
	repo         store
	users        userStore
	tokens       tokenStore
	reviews      upcomingReviews
	mailer       promptMailer
	emailEnabled bool
	frontendURL  string
	// oneClickBase is the API origin for RFC 8058 links, or "" when it is not
	// HTTPS, in which case the List-Unsubscribe headers are left out.
	oneClickBase string
	now          func() time.Time
}

// NewService wires the weekly prompt. apiBaseURL must be the public HTTPS
// origin of the API for one-click unsubscribe to work; otherwise the headers
// are omitted and an error is logged once here.
func NewService(repo *Repository, users *user.Repository, tokens *emailtoken.Repository, reviews *review.Service,
	m mailer.Mailer, emailEnabled bool, frontendURL, apiBaseURL string) *Service {
	return newService(repo, users, tokens, reviews, m, emailEnabled, frontendURL, apiBaseURL, time.Now)
}

func newService(repo store, users userStore, tokens tokenStore, reviews upcomingReviews, m promptMailer,
	emailEnabled bool, frontendURL, apiBaseURL string, now func() time.Time) *Service {
	base := strings.TrimRight(apiBaseURL, "/")
	if !strings.HasPrefix(base, "https://") {
		if emailEnabled {
			slog.Error("API_PUBLIC_URL is not an HTTPS origin; weekly prompt emails will go out without one-click unsubscribe headers")
		}
		base = ""
	}
	return &Service{
		repo:         repo,
		users:        users,
		tokens:       tokens,
		reviews:      reviews,
		mailer:       m,
		emailEnabled: emailEnabled,
		frontendURL:  strings.TrimRight(frontendURL, "/"),
		oneClickBase: base,
		now:          now,
	}
}

// ── Signed in ───────────────────────────────────────────────────────────────

// Get returns the weekly prompt settings. A user with no row gets the
// defaults, off.
func (s *Service) Get(ctx context.Context, userID uuid.UUID, now time.Time) (WeeklyPrompt, error) {
	u, err := s.users.GetByID(ctx, userID)
	if err != nil {
		return WeeklyPrompt{}, fmt.Errorf("loading user: %w", err)
	}
	prefs, _, err := s.repo.Get(ctx, userID)
	if err != nil {
		return WeeklyPrompt{}, err
	}

	offer := false
	if !prefs.Enabled && prefs.OfferDismissedAt == nil {
		n, err := s.repo.WinCountUpTo(ctx, userID, offerMinWins)
		if err != nil {
			return WeeklyPrompt{}, err
		}
		offer = n >= offerMinWins
	}

	status := prefs.status()
	out := WeeklyPrompt{
		Enabled:        prefs.Enabled,
		Status:         status,
		Weekday:        prefs.Weekday,
		Slot:           prefs.Slot,
		SlotTime:       slotTime(prefs.Slot),
		Timezone:       u.Timezone,
		PausedAt:       utcPtr(prefs.PausedAt),
		EmailAvailable: s.emailEnabled && u.EmailVerified,
		OfferEligible:  offer,
	}
	if status == StatusActive {
		next := nextPromptAt(now, types.LocationOrUTC(u.Timezone), prefs.Weekday, prefs.Slot).UTC()
		out.NextPromptAt = &next
	}
	return out, nil
}

// Update applies a partial update. The time zone is written to the user, the
// single source of truth for it.
func (s *Service) Update(ctx context.Context, userID uuid.UUID, req UpdateRequest, now time.Time) (WeeklyPrompt, error) {
	if req.Weekday != nil && (*req.Weekday < 1 || *req.Weekday > 5) {
		return WeeklyPrompt{}, &ValidationError{"weekday must be a number from 1 (Monday) to 5 (Friday)"}
	}
	if req.Slot != nil {
		if _, ok := slotHour[*req.Slot]; !ok {
			return WeeklyPrompt{}, &ValidationError{"slot must be one of: morning, afternoon, evening"}
		}
	}
	if req.Timezone != nil {
		if _, err := types.ValidateTimezone(*req.Timezone); err != nil {
			return WeeklyPrompt{}, &ValidationError{err.Error()}
		}
	}

	u, err := s.users.GetByID(ctx, userID)
	if err != nil {
		return WeeklyPrompt{}, fmt.Errorf("loading user: %w", err)
	}
	prefs, _, err := s.repo.Get(ctx, userID)
	if err != nil {
		return WeeklyPrompt{}, err
	}

	enabled := prefs.Enabled
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	if enabled && !prefs.Enabled && req.Timezone == nil && u.Timezone == nil {
		return WeeklyPrompt{}, &ValidationError{"timezone is required to turn on the weekly prompt"}
	}
	weekday := prefs.Weekday
	if req.Weekday != nil {
		weekday = *req.Weekday
	}
	slot := prefs.Slot
	if req.Slot != nil {
		slot = *req.Slot
	}

	if req.Timezone != nil {
		if _, _, err := s.users.SetTimezone(ctx, userID, *req.Timezone, false); err != nil {
			return WeeklyPrompt{}, err
		}
	}
	if err := s.repo.SaveSettings(ctx, userID, enabled, weekday, slot); err != nil {
		return WeeklyPrompt{}, err
	}
	return s.Get(ctx, userID, now)
}

// Resume lifts an auto pause. It is a no-op when already active and a
// conflict when the prompt is off.
func (s *Service) Resume(ctx context.Context, userID uuid.UUID, now time.Time) (WeeklyPrompt, error) {
	prefs, _, err := s.repo.Get(ctx, userID)
	if err != nil {
		return WeeklyPrompt{}, err
	}
	if !prefs.Enabled {
		return WeeklyPrompt{}, &ConflictError{"the weekly prompt is off; turn it on instead"}
	}
	if prefs.PausedAt != nil {
		if err := s.repo.Activate(ctx, userID); err != nil {
			return WeeklyPrompt{}, err
		}
	}
	return s.Get(ctx, userID, now)
}

// Summary feeds the dashboard card.
func (s *Service) Summary(ctx context.Context, userID uuid.UUID, now time.Time) (Summary, error) {
	u, err := s.users.GetByID(ctx, userID)
	if err != nil {
		return Summary{}, fmt.Errorf("loading user: %w", err)
	}
	prefs, _, err := s.repo.Get(ctx, userID)
	if err != nil {
		return Summary{}, err
	}
	loc := types.LocationOrUTC(u.Timezone)
	weekStart := localWeekStart(now, loc)

	created, err := s.repo.WinCreatedTimes(ctx, userID, addLocalDays(weekStart, -7*7))
	if err != nil {
		return Summary{}, err
	}
	weeks, logged := eightWeeks(weekStart, created, loc)
	loggedThisWeek := weeks[len(weeks)-1].Logged

	hasAny := logged > 0
	if !hasAny {
		n, err := s.repo.WinCountUpTo(ctx, userID, 1)
		if err != nil {
			return Summary{}, err
		}
		hasAny = n > 0
	}

	current := weekDate(weekStart)
	dismissed := prefs.CardDismissedWeek != nil && prefs.CardDismissedWeek.String() == current.String()
	dayStarted := !now.Before(addLocalDays(weekStart, prefs.Weekday-1))

	card := Card{
		Show:      prefs.status() == StatusActive && dayStarted && !loggedThisWeek && !dismissed,
		Questions: questionsForWeek(weekStart),
	}
	if dismissed {
		until := weekDate(addLocalDays(weekStart, 7+prefs.Weekday-1))
		card.HiddenUntil = &until
	}

	return Summary{
		Timezone:         u.Timezone,
		CurrentWeekStart: current,
		Weeks:            weeks,
		WeeksLogged:      logged,
		HasAnyWins:       hasAny,
		LoggedThisWeek:   loggedThisWeek,
		Card:             card,
	}, nil
}

// DismissCard hides the card until the chosen weekday next week, which it
// returns.
func (s *Service) DismissCard(ctx context.Context, userID uuid.UUID, now time.Time) (types.Date, error) {
	u, err := s.users.GetByID(ctx, userID)
	if err != nil {
		return types.Date{}, fmt.Errorf("loading user: %w", err)
	}
	prefs, _, err := s.repo.Get(ctx, userID)
	if err != nil {
		return types.Date{}, err
	}
	weekStart := localWeekStart(now, types.LocationOrUTC(u.Timezone))
	if err := s.repo.DismissCard(ctx, userID, weekDate(weekStart)); err != nil {
		return types.Date{}, err
	}
	return weekDate(addLocalDays(weekStart, 7+prefs.Weekday-1)), nil
}

// DismissOffer stops the wins list offering the prompt.
func (s *Service) DismissOffer(ctx context.Context, userID uuid.UUID) error {
	return s.repo.DismissOffer(ctx, userID)
}

// ── Email links ─────────────────────────────────────────────────────────────

// resolve maps a token to its owner. Every failure is ErrInvalidLink, apart
// from database errors, which are reported as such.
func (s *Service) resolve(ctx context.Context, token string, now time.Time) (user.User, []byte, error) {
	if !emailtoken.WellFormed(token) {
		return user.User{}, nil, ErrInvalidLink
	}
	hash := emailtoken.Hash(token)
	userID, purpose, err := s.tokens.Lookup(ctx, hash, now)
	if err != nil {
		if errors.Is(err, emailtoken.ErrNotFound) {
			return user.User{}, nil, ErrInvalidLink
		}
		return user.User{}, nil, err
	}
	if purpose != emailtoken.PurposeWeeklyPrompt {
		return user.User{}, nil, ErrInvalidLink
	}
	u, err := s.users.GetByID(ctx, userID)
	if err != nil {
		// The token row cascades with the user, so this is a race with
		// account deletion: treat it as a dead link.
		return user.User{}, nil, ErrInvalidLink
	}
	return u, hash, nil
}

func (s *Service) linkStatus(ctx context.Context, u user.User, now time.Time) (EmailActionStatus, error) {
	prefs, _, err := s.repo.Get(ctx, u.ID)
	if err != nil {
		return EmailActionStatus{}, err
	}
	state := PromptState{
		Enabled:  prefs.Enabled,
		Paused:   prefs.PausedAt != nil,
		Weekday:  prefs.Weekday,
		Slot:     prefs.Slot,
		SlotTime: slotTime(prefs.Slot),
		Timezone: u.Timezone,
	}
	if prefs.status() == StatusActive {
		next := nextPromptAt(now, types.LocationOrUTC(u.Timezone), prefs.Weekday, prefs.Slot).UTC()
		state.NextPromptAt = &next
	}
	return EmailActionStatus{Purpose: emailtoken.PurposeWeeklyPrompt, WeeklyPrompt: state}, nil
}

// EmailStatus is the read only view behind GET /email-actions/:token. It
// never changes anything, because link scanners fetch these URLs.
func (s *Service) EmailStatus(ctx context.Context, token string) (EmailActionStatus, error) {
	now := s.now()
	u, _, err := s.resolve(ctx, token, now)
	if err != nil {
		return EmailActionStatus{}, err
	}
	return s.linkStatus(ctx, u, now)
}

// ValidAction reports whether action is one a token may take.
func ValidAction(action string) bool {
	switch action {
	case ActionTurnOff, ActionTurnOn, ActionResume, ActionPause:
		return true
	}
	return false
}

// ApplyEmailAction carries out one of the four token actions. Each is
// idempotent. A token can do nothing else.
func (s *Service) ApplyEmailAction(ctx context.Context, token, action string) (EmailActionStatus, error) {
	if !ValidAction(action) {
		return EmailActionStatus{}, &ValidationError{"action must be one of: turn_off, turn_on, resume, pause"}
	}
	now := s.now()
	u, hash, err := s.resolve(ctx, token, now)
	if err != nil {
		return EmailActionStatus{}, err
	}

	switch action {
	case ActionTurnOff:
		err = s.repo.TurnOff(ctx, u.ID)
	case ActionTurnOn, ActionResume:
		// Turning on needs a zone to schedule in. Without one the user must
		// sign in, where the browser supplies it.
		if u.Timezone == nil {
			return EmailActionStatus{}, &ConflictError{"sign in to turn the weekly prompt back on"}
		}
		err = s.repo.Activate(ctx, u.ID)
	case ActionPause:
		err = s.repo.Pause(ctx, u.ID, now)
	}
	if err != nil {
		return EmailActionStatus{}, err
	}
	if err := s.tokens.Touch(ctx, hash); err != nil {
		slog.Warn("weekly prompt: recording token use failed", "error", err)
	}
	return s.linkStatus(ctx, u, now)
}

// OneClickUnsubscribe is the RFC 8058 POST: the same effect as turn_off.
func (s *Service) OneClickUnsubscribe(ctx context.Context, token string) error {
	_, err := s.ApplyEmailAction(ctx, token, ActionTurnOff)
	return err
}

// RedirectPath is where a browser that opens the List-Unsubscribe URL with a
// GET is sent: the confirmation page, which acts only on a button press.
func (s *Service) RedirectPath(token string) string {
	return s.frontendURL + "/unsubscribe/" + url.PathEscape(token)
}

// ── Sweep ───────────────────────────────────────────────────────────────────

// RunSweep sends the prompts due now. It runs every 15 minutes; a database
// claim per user per local week means at most one email a week, however many
// ticks or instances run.
func (s *Service) RunSweep(ctx context.Context) {
	users, err := s.repo.ListActive(ctx)
	if err != nil {
		slog.Error("weekly prompt: listing active users failed", "error", err)
		return
	}
	now := s.now()
	var sent int
	for _, u := range users {
		ok, err := s.sweepUser(ctx, u, now)
		if err != nil {
			slog.Error("weekly prompt: user failed", "user_id", u.UserID, "error", err)
			continue
		}
		if ok {
			sent++
		}
	}
	if sent > 0 {
		slog.Info("weekly prompt sweep complete", "emails", sent)
	}
}

// sweepUser handles one user and reports whether an email went out.
func (s *Service) sweepUser(ctx context.Context, u ActiveUser, now time.Time) (bool, error) {
	// Dashboard only users never get emails and so never auto pause.
	if !s.emailEnabled || !u.EmailVerified {
		return false, nil
	}
	if u.Timezone == nil {
		slog.Warn("weekly prompt: active user has no time zone", "user_id", u.UserID)
		return false, nil
	}
	loc, err := types.ValidateTimezone(*u.Timezone)
	if err != nil {
		slog.Warn("weekly prompt: stored time zone does not load", "user_id", u.UserID)
		return false, nil
	}

	due, weekStart := isDue(now, loc, u.Prefs)
	if !due {
		return false, nil
	}
	week := weekDate(weekStart)

	// Skip rule: a win already logged this week means no email.
	logged, err := s.repo.WinCreatedSince(ctx, u.UserID, weekStart)
	if err != nil {
		return false, err
	}
	if logged {
		_, claimed, err := s.repo.ClaimSend(ctx, u.UserID, week, kindSkipped, sendSkipped)
		if err != nil {
			return false, err
		}
		if claimed {
			return false, s.repo.SetUnanswered(ctx, u.UserID, 0)
		}
		return false, nil
	}

	// A win logged after the last prompt answers it.
	unanswered := u.Prefs.UnansweredCount
	if unanswered > 0 {
		last, err := s.repo.LastSentPrompt(ctx, u.UserID)
		if err != nil {
			return false, err
		}
		if last != nil {
			answered, err := s.repo.WinCreatedSince(ctx, u.UserID, *last)
			if err != nil {
				return false, err
			}
			if answered {
				if err := s.repo.SetUnanswered(ctx, u.UserID, 0); err != nil {
					return false, err
				}
				unanswered = 0
			}
		}
	}

	kind := kindPrompt
	if unanswered >= pauseAfter {
		kind = kindPauseNotice
	}
	id, claimed, err := s.repo.ClaimSend(ctx, u.UserID, week, kind, sendClaimed)
	if err != nil {
		return false, err
	}
	if !claimed {
		retryID, retryKind, ok, err := s.repo.RetryFailedSend(ctx, u.UserID, week)
		if err != nil || !ok {
			return false, err
		}
		id, kind = retryID, retryKind
	}

	if kind == kindPauseNotice {
		return s.sendPauseNotice(ctx, u, id, now)
	}
	return s.sendPrompt(ctx, u, id, weekStart, loc, now)
}

// mint creates a fresh token for one email.
func (s *Service) mint(ctx context.Context, userID uuid.UUID, now time.Time) (string, error) {
	token, hash, err := emailtoken.Generate()
	if err != nil {
		return "", err
	}
	if err := s.tokens.Create(ctx, userID, emailtoken.PurposeWeeklyPrompt, hash, now.Add(emailtoken.Lifetime)); err != nil {
		return "", err
	}
	return token, nil
}

// finish records a send's outcome. A failed send is reported to the caller.
func (s *Service) finish(ctx context.Context, id uuid.UUID, sendErr error) (bool, error) {
	status := sendSent
	if sendErr != nil {
		status = sendFailed
	}
	if err := s.repo.MarkSend(ctx, id, status); err != nil {
		slog.Error("weekly prompt: recording send outcome failed", "send_id", id, "status", status, "error", err)
	}
	return sendErr == nil, sendErr
}

func (s *Service) sendPauseNotice(ctx context.Context, u ActiveUser, id uuid.UUID, now time.Time) (bool, error) {
	if err := s.repo.Pause(ctx, u.UserID, now); err != nil {
		return s.finish(ctx, id, err)
	}
	token, err := s.mint(ctx, u.UserID, now)
	if err != nil {
		return s.finish(ctx, id, err)
	}
	data := mailer.WeeklyPromptPausedData{
		ResumePageURL: s.frontendURL + "/resume/" + url.PathEscape(token),
		SettingsURL:   s.frontendURL + "/profile#reminders",
	}
	return s.finish(ctx, id, s.mailer.SendWeeklyPromptPaused(u.Email, u.Name, data))
}

func (s *Service) sendPrompt(ctx context.Context, u ActiveUser, id uuid.UUID, weekStart time.Time, loc *time.Location, now time.Time) (bool, error) {
	token, err := s.mint(ctx, u.UserID, now)
	if err != nil {
		return s.finish(ctx, id, err)
	}
	data, err := s.promptData(ctx, u, weekStart, loc, now, token)
	if err != nil {
		return s.finish(ctx, id, err)
	}
	ok, err := s.finish(ctx, id, s.mailer.SendWeeklyPrompt(u.Email, u.Name, data))
	if ok {
		if err := s.repo.IncrementUnanswered(ctx, u.UserID); err != nil {
			slog.Error("weekly prompt: incrementing unanswered count failed", "user_id", u.UserID, "error", err)
		}
	}
	return ok, err
}

// promptData builds the weekly prompt email. Only titles, companies,
// certificate names and dates go in: never notes, costs or pay.
func (s *Service) promptData(ctx context.Context, u ActiveUser, weekStart time.Time, loc *time.Location, now time.Time, token string) (mailer.WeeklyPromptData, error) {
	var questions []mailer.PromptLink
	for _, q := range questionsForWeek(weekStart) {
		query := url.Values{"new": {"1"}, "category": {q.Category}}
		questions = append(questions, mailer.PromptLink{
			Text: q.Text,
			URL:  s.frontendURL + "/wins?" + query.Encode(),
		})
	}

	created, err := s.repo.WinCreatedTimes(ctx, u.UserID, addLocalDays(weekStart, -7*7))
	if err != nil {
		return mailer.WeeklyPromptData{}, err
	}
	weeks, logged := eightWeeks(weekStart, created, loc)
	hasAny := logged > 0
	if !hasAny {
		n, err := s.repo.WinCountUpTo(ctx, u.UserID, 1)
		if err != nil {
			return mailer.WeeklyPromptData{}, err
		}
		hasAny = n > 0
	}
	var cells [8]bool
	for i, w := range weeks {
		cells[i] = w.Logged
	}

	escaped := url.PathEscape(token)
	data := mailer.WeeklyPromptData{
		Questions:          questions,
		ShowWeeks:          hasAny,
		WeeksLogged:        logged,
		Weeks:              cells,
		ComingUp:           s.comingUp(ctx, u.UserID, loc, now),
		ScheduleLine:       scheduleLine(u.Prefs.Weekday, u.Prefs.Slot, *u.Timezone),
		SettingsURL:        s.frontendURL + "/profile#reminders",
		UnsubscribePageURL: s.frontendURL + "/unsubscribe/" + escaped,
	}
	if s.oneClickBase != "" {
		data.OneClickURL = s.oneClickBase + "/api/v1/email-actions/" + escaped + "/unsubscribe"
	}
	return data, nil
}

// comingUp lists at most two things due soon: the review in its window, then
// the certificate expiring soonest within 30 days. Failures here only drop
// the block; they never stop the prompt.
func (s *Service) comingUp(ctx context.Context, userID uuid.UUID, loc *time.Location, now time.Time) []mailer.ComingUpItem {
	var items []mailer.ComingUpItem

	if s.reviews != nil {
		up, err := s.reviews.Upcoming(ctx, userID, now)
		if err != nil {
			slog.Warn("weekly prompt: loading upcoming review failed", "user_id", userID, "error", err)
		} else {
			for _, r := range up.Upcoming {
				if !r.InWindow || r.RecentPacket {
					continue
				}
				items = append(items, mailer.ComingUpItem{
					Text: fmt.Sprintf("Your %s at %s is %s, on %s.",
						r.Label, r.Company, review.RelativePhrase(r.DaysUntil), review.BritishDate(r.ReviewDate)),
					LinkText: "Start your review packet",
					URL:      s.frontendURL + r.PacketPath,
				})
				break
			}
		}
	}

	today := types.DateIn(now, loc)
	cert, err := s.repo.CertExpiringSoon(ctx, userID, today, certWindowDays)
	if err != nil {
		slog.Warn("weekly prompt: loading expiring certificate failed", "user_id", userID, "error", err)
	} else if cert != nil {
		days := int(cert.ExpiryDate.Sub(today.Time).Hours() / 24)
		items = append(items, mailer.ComingUpItem{
			Text: fmt.Sprintf("%s expires on %s, %s.",
				cert.Name, review.BritishDate(cert.ExpiryDate), dayPhrase(days)),
			LinkText: "Review certification",
			URL:      s.frontendURL + "/certifications/" + cert.ID.String() + "/edit",
		})
	}
	return items
}

// dayPhrase is "today", "tomorrow" or "in 24 days".
func dayPhrase(days int) string {
	switch {
	case days <= 0:
		return "today"
	case days == 1:
		return "tomorrow"
	default:
		return fmt.Sprintf("in %d days", days)
	}
}

func utcPtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}
