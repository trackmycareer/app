package weeklyprompt

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/trackmycareer/app/internal/emailtoken"
	"github.com/trackmycareer/app/internal/mailer"
	"github.com/trackmycareer/app/internal/review"
	"github.com/trackmycareer/app/internal/user"
	"github.com/trackmycareer/app/pkg/types"
)

// fakeRepo mirrors the SQL semantics of Repository in memory, including the
// claim's ON CONFLICT DO NOTHING.

type sendRow struct {
	id       uuid.UUID
	kind     string
	status   string
	attempts int
	sentAt   *time.Time
}

type fakeRepo struct {
	mu    sync.Mutex
	clock func() time.Time
	prefs map[uuid.UUID]*Preferences
	sends map[string]*sendRow // userID|week
	wins  map[uuid.UUID][]time.Time
	certs map[uuid.UUID]*CertDue
	users map[uuid.UUID]*user.User
}

func newFakeRepo(clock func() time.Time) *fakeRepo {
	return &fakeRepo{
		clock: clock,
		prefs: map[uuid.UUID]*Preferences{},
		sends: map[string]*sendRow{},
		wins:  map[uuid.UUID][]time.Time{},
		certs: map[uuid.UUID]*CertDue{},
		users: map[uuid.UUID]*user.User{},
	}
}

func sendKey(userID uuid.UUID, week types.Date) string { return userID.String() + "|" + week.String() }

func (f *fakeRepo) row(userID uuid.UUID) *Preferences {
	p, ok := f.prefs[userID]
	if !ok {
		d := DefaultPreferences()
		p = &d
		f.prefs[userID] = p
	}
	return p
}

func (f *fakeRepo) Get(_ context.Context, userID uuid.UUID) (Preferences, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if p, ok := f.prefs[userID]; ok {
		return *p, true, nil
	}
	return DefaultPreferences(), false, nil
}

func (f *fakeRepo) SaveSettings(_ context.Context, userID uuid.UUID, enabled bool, weekday int, slot string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	p := f.row(userID)
	now := f.clock()
	turningOn := enabled && !p.Enabled
	stayingOn := enabled && p.Enabled
	p.Enabled, p.Weekday, p.Slot = enabled, weekday, slot
	if turningOn {
		p.EnabledAt = &now
		p.UnansweredCount = 0
	}
	if !stayingOn {
		p.PausedAt = nil
	}
	return nil
}

func (f *fakeRepo) Activate(_ context.Context, userID uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	p := f.row(userID)
	if p.Enabled && p.PausedAt == nil {
		return nil
	}
	now := f.clock()
	p.Enabled, p.PausedAt, p.UnansweredCount, p.EnabledAt = true, nil, 0, &now
	return nil
}

func (f *fakeRepo) TurnOff(_ context.Context, userID uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if p, ok := f.prefs[userID]; ok && p.Enabled {
		p.Enabled, p.PausedAt = false, nil
	}
	return nil
}

func (f *fakeRepo) Pause(_ context.Context, userID uuid.UUID, at time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if p, ok := f.prefs[userID]; ok && p.Enabled && p.PausedAt == nil {
		p.PausedAt = &at
	}
	return nil
}

func (f *fakeRepo) SetUnanswered(_ context.Context, userID uuid.UUID, n int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.row(userID).UnansweredCount = n
	return nil
}

func (f *fakeRepo) IncrementUnanswered(_ context.Context, userID uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.row(userID).UnansweredCount++
	return nil
}

func (f *fakeRepo) DismissCard(_ context.Context, userID uuid.UUID, week types.Date) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.row(userID).CardDismissedWeek = &week
	return nil
}

func (f *fakeRepo) DismissOffer(_ context.Context, userID uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	p := f.row(userID)
	if p.OfferDismissedAt == nil {
		now := f.clock()
		p.OfferDismissedAt = &now
	}
	return nil
}

func (f *fakeRepo) ListActive(context.Context) ([]ActiveUser, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []ActiveUser
	for id, p := range f.prefs {
		if !p.Enabled || p.PausedAt != nil {
			continue
		}
		u := f.users[id]
		out = append(out, ActiveUser{
			UserID: id, Email: u.Email, Name: u.Name, EmailVerified: u.EmailVerified,
			Timezone: u.Timezone, Prefs: *p,
		})
	}
	return out, nil
}

func (f *fakeRepo) ClaimSend(_ context.Context, userID uuid.UUID, week types.Date, kind, status string) (uuid.UUID, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	key := sendKey(userID, week)
	if _, ok := f.sends[key]; ok {
		return uuid.Nil, false, nil
	}
	r := &sendRow{id: uuid.New(), kind: kind, status: status, attempts: 1}
	f.sends[key] = r
	return r.id, true, nil
}

func (f *fakeRepo) RetryFailedSend(_ context.Context, userID uuid.UUID, week types.Date) (uuid.UUID, string, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	r, ok := f.sends[sendKey(userID, week)]
	if !ok || r.status != sendFailed || r.attempts >= 2 {
		return uuid.Nil, "", false, nil
	}
	r.status = sendClaimed
	r.attempts++
	return r.id, r.kind, true, nil
}

func (f *fakeRepo) MarkSend(_ context.Context, id uuid.UUID, status string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, r := range f.sends {
		if r.id == id {
			r.status = status
			if status == sendSent {
				now := f.clock()
				r.sentAt = &now
			}
		}
	}
	return nil
}

func (f *fakeRepo) LastSentPrompt(_ context.Context, userID uuid.UUID) (*time.Time, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var last *time.Time
	prefix := userID.String() + "|"
	for k, r := range f.sends {
		if len(k) > len(prefix) && k[:len(prefix)] == prefix && r.kind == kindPrompt && r.status == sendSent && r.sentAt != nil {
			if last == nil || r.sentAt.After(*last) {
				last = r.sentAt
			}
		}
	}
	return last, nil
}

func (f *fakeRepo) WinCreatedSince(_ context.Context, userID uuid.UUID, since time.Time) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, t := range f.wins[userID] {
		if !t.Before(since) {
			return true, nil
		}
	}
	return false, nil
}

func (f *fakeRepo) WinCreatedTimes(_ context.Context, userID uuid.UUID, since time.Time) ([]time.Time, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []time.Time
	for _, t := range f.wins[userID] {
		if !t.Before(since) {
			out = append(out, t)
		}
	}
	return out, nil
}

func (f *fakeRepo) WinCountUpTo(_ context.Context, userID uuid.UUID, limit int) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return min(len(f.wins[userID]), limit), nil
}

func (f *fakeRepo) CertExpiringSoon(_ context.Context, userID uuid.UUID, _ types.Date, _ int) (*CertDue, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.certs[userID], nil
}

// GetByID and SetTimezone make fakeRepo the user store too.
func (f *fakeRepo) GetByID(_ context.Context, id uuid.UUID) (user.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	u, ok := f.users[id]
	if !ok {
		return user.User{}, errors.New("user not found")
	}
	return *u, nil
}

func (f *fakeRepo) SetTimezone(_ context.Context, id uuid.UUID, tz string, onlyIfUnset bool) (string, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	u := f.users[id]
	if onlyIfUnset && u.Timezone != nil {
		return *u.Timezone, false, nil
	}
	u.Timezone = &tz
	return tz, true, nil
}

type fakeTokens struct {
	mu      sync.Mutex
	byHash  map[string]tokenRow
	touched int
}

type tokenRow struct {
	userID  uuid.UUID
	purpose string
	expires time.Time
}

func newFakeTokens() *fakeTokens { return &fakeTokens{byHash: map[string]tokenRow{}} }

func (f *fakeTokens) Create(_ context.Context, userID uuid.UUID, purpose string, hash []byte, expiresAt time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.byHash[string(hash)] = tokenRow{userID, purpose, expiresAt}
	return nil
}

func (f *fakeTokens) Lookup(_ context.Context, hash []byte, now time.Time) (uuid.UUID, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	r, ok := f.byHash[string(hash)]
	if !ok || !r.expires.After(now) {
		return uuid.Nil, "", emailtoken.ErrNotFound
	}
	return r.userID, r.purpose, nil
}

func (f *fakeTokens) Touch(context.Context, []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.touched++
	return nil
}

// issue stores a token for a user and returns it.
func (f *fakeTokens) issue(userID uuid.UUID, purpose string, expires time.Time) string {
	token, hash, _ := emailtoken.Generate()
	f.byHash[string(hash)] = tokenRow{userID, purpose, expires}
	return token
}

type fakeMailer struct {
	mu      sync.Mutex
	prompts []mailer.WeeklyPromptData
	paused  []mailer.WeeklyPromptPausedData
	fail    bool
}

func (f *fakeMailer) SendWeeklyPrompt(_, _ string, d mailer.WeeklyPromptData) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail {
		return errors.New("smtp down")
	}
	f.prompts = append(f.prompts, d)
	return nil
}

func (f *fakeMailer) SendWeeklyPromptPaused(_, _ string, d mailer.WeeklyPromptPausedData) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail {
		return errors.New("smtp down")
	}
	f.paused = append(f.paused, d)
	return nil
}

type fakeReviews struct {
	up  review.Upcoming
	err error
}

func (f fakeReviews) Upcoming(context.Context, uuid.UUID, time.Time) (review.Upcoming, error) {
	return f.up, f.err
}
