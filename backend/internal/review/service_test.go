package review

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/trackmycareer/app/internal/mailer"
	"github.com/trackmycareer/app/internal/notification"
	"github.com/trackmycareer/app/pkg/types"
)

type fakeStore struct {
	tz           *string
	lead         int
	roles        []Role
	discovery    []Discovery
	due          []DueRole
	lastEnd      map[uuid.UUID]*types.Date
	recentPacket map[uuid.UUID]bool
	recentNote   map[uuid.UUID]bool
	err          error
}

func (f *fakeStore) UserContext(context.Context, uuid.UUID) (*string, int, error) {
	return f.tz, f.lead, f.err
}
func (f *fakeStore) ListForUser(context.Context, uuid.UUID) ([]Role, error) { return f.roles, f.err }
func (f *fakeStore) ListDiscovery(context.Context, uuid.UUID) ([]Discovery, error) {
	return f.discovery, f.err
}
func (f *fakeStore) ListDue(context.Context) ([]DueRole, error) { return f.due, f.err }
func (f *fakeStore) LastRolePacketEnd(_ context.Context, _, jobID uuid.UUID) (*types.Date, error) {
	return f.lastEnd[jobID], nil
}
func (f *fakeStore) RecentRolePacket(_ context.Context, _, jobID uuid.UUID, _ time.Time) (bool, error) {
	return f.recentPacket[jobID], nil
}
func (f *fakeStore) RecentReviewNotification(_ context.Context, jobID uuid.UUID, _ time.Time) (bool, error) {
	return f.recentNote[jobID], nil
}

type fakeNotifier struct {
	created []*notification.Notification
	keys    map[string]bool
	marked  int
}

func (f *fakeNotifier) Create(_ context.Context, n *notification.Notification) (bool, error) {
	if f.keys == nil {
		f.keys = map[string]bool{}
	}
	if n.DedupKey != nil && f.keys[*n.DedupKey] {
		return false, nil
	}
	if n.DedupKey != nil {
		f.keys[*n.DedupKey] = true
	}
	n.ID = uuid.New()
	f.created = append(f.created, n)
	return true, nil
}
func (f *fakeNotifier) MarkEmailSent(context.Context, uuid.UUID) error { f.marked++; return nil }

type fakeMailer struct {
	sent []mailer.ReviewReminderData
	err  error
}

func (f *fakeMailer) SendReviewReminder(_, _ string, data mailer.ReviewReminderData) error {
	if f.err != nil {
		return f.err
	}
	f.sent = append(f.sent, data)
	return nil
}

var (
	jobA = uuid.MustParse("8b0c0000-0000-4000-8000-000000000001")
	// Friday 4 December 2026, 08:00 UTC: the January review with a 4 week
	// lead time opens today.
	sweepNow = time.Date(2026, 12, 4, 8, 0, 0, 0, time.UTC)
)

func dueRole(mod func(*DueRole)) DueRole {
	r := DueRole{
		Role: Role{
			JobID: jobA, Title: "Senior Software Engineer", Company: "Ledgerline",
			StartDate: d("2024-03-01"), Months: []int{1, 7},
		},
		UserID: uuid.New(), Email: "sam@example.com", Name: "Sam",
		LeadWeeks: 4, ChannelEmail: true, ChannelInApp: true,
	}
	if mod != nil {
		mod(&r)
	}
	return r
}

func TestRunDaily(t *testing.T) {
	auckland := "Pacific/Auckland"
	la := "America/Los_Angeles"

	tests := []struct {
		name         string
		role         DueRole
		emailEnabled bool
		recentPacket bool
		recentNote   bool
		wantCreated  bool
		wantEmails   int
		wantRead     bool
		wantTitle    string
	}{
		{name: "window opens today", role: dueRole(nil), emailEnabled: true, wantCreated: true, wantEmails: 1, wantTitle: "Your January review is in 4 weeks"},
		{name: "before the window", role: dueRole(func(r *DueRole) { r.LeadWeeks = 2 }), emailEnabled: true},
		{name: "six week lead is inside", role: dueRole(func(r *DueRole) { r.LeadWeeks = 6 }), emailEnabled: true, wantCreated: true, wantEmails: 1},
		{name: "review day itself sends nothing", role: dueRole(func(r *DueRole) { r.NextDate = dp("2026-12-04") }), emailEnabled: true},
		{name: "exact date tomorrow", role: dueRole(func(r *DueRole) { r.NextDate = dp("2026-12-05") }), emailEnabled: true, wantCreated: true, wantEmails: 1, wantTitle: "Your December review is tomorrow"},
		{name: "recent packet suppresses", role: dueRole(nil), emailEnabled: true, recentPacket: true},
		{name: "recent notification suppresses", role: dueRole(nil), emailEnabled: true, recentNote: true},
		{name: "email channel off", role: dueRole(func(r *DueRole) { r.ChannelEmail = false }), emailEnabled: true, wantCreated: true},
		{name: "in-app channel off is created read", role: dueRole(func(r *DueRole) { r.ChannelInApp = false }), emailEnabled: true, wantCreated: true, wantEmails: 1, wantRead: true},
		{name: "no SMTP sends no email", role: dueRole(nil), emailEnabled: false, wantCreated: true},
		{name: "no months and no date", role: dueRole(func(r *DueRole) { r.Months = nil }), emailEnabled: true},
		// 08:00 UTC on 4 Dec is 21:00 on 4 Dec in Auckland: inside the window.
		{name: "zone ahead of UTC", role: dueRole(func(r *DueRole) { r.Timezone = &auckland }), emailEnabled: true, wantCreated: true, wantEmails: 1},
		// 08:00 UTC on 4 Dec is 00:00 on 4 Dec in Los Angeles: just inside.
		{name: "zone behind UTC", role: dueRole(func(r *DueRole) { r.Timezone = &la }), emailEnabled: true, wantCreated: true, wantEmails: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st := &fakeStore{
				due:          []DueRole{tt.role},
				recentPacket: map[uuid.UUID]bool{jobA: tt.recentPacket},
				recentNote:   map[uuid.UUID]bool{jobA: tt.recentNote},
			}
			notes := &fakeNotifier{}
			m := &fakeMailer{}
			svc := newService(st, notes, m, tt.emailEnabled, "https://app.example/", func() time.Time { return sweepNow })

			svc.RunDaily(context.Background())

			if got := len(notes.created) == 1; got != tt.wantCreated {
				t.Fatalf("created = %d, want created=%v", len(notes.created), tt.wantCreated)
			}
			if len(m.sent) != tt.wantEmails {
				t.Fatalf("emails = %d, want %d", len(m.sent), tt.wantEmails)
			}
			if notes.marked != tt.wantEmails {
				t.Errorf("marked sent = %d, want %d", notes.marked, tt.wantEmails)
			}
			if !tt.wantCreated {
				return
			}
			n := notes.created[0]
			if (n.ReadAt != nil) != tt.wantRead {
				t.Errorf("read = %v, want %v", n.ReadAt != nil, tt.wantRead)
			}
			if tt.wantTitle != "" && n.Title != tt.wantTitle {
				t.Errorf("title = %q, want %q", n.Title, tt.wantTitle)
			}
			if n.Type != notification.TypeReviewUpcoming || n.RelatedJobID == nil || *n.RelatedJobID != jobA {
				t.Errorf("unexpected notification %+v", n)
			}
			if n.Body != "Start your packet for Senior Software Engineer, Ledgerline." {
				t.Errorf("body = %q", n.Body)
			}
			if n.Link == nil || !strings.HasPrefix(*n.Link, "/packets/new?") || strings.Contains(*n.Link, "to=") {
				t.Errorf("link = %v, want a builder path with no to", n.Link)
			}
			if n.DedupKey == nil || !strings.HasPrefix(*n.DedupKey, "review:"+jobA.String()+":") {
				t.Errorf("dedup key = %v", n.DedupKey)
			}
			if len(m.sent) == 1 && !strings.HasPrefix(m.sent[0].PacketURL, "https://app.example/packets/new?") {
				t.Errorf("packet URL = %q", m.sent[0].PacketURL)
			}
		})
	}
}

func TestRunDailyIsIdempotent(t *testing.T) {
	st := &fakeStore{due: []DueRole{dueRole(nil)}}
	notes := &fakeNotifier{}
	m := &fakeMailer{}
	svc := newService(st, notes, m, true, "https://app.example", func() time.Time { return sweepNow })

	svc.RunDaily(context.Background())
	svc.RunDaily(context.Background())

	if len(notes.created) != 1 || len(m.sent) != 1 {
		t.Fatalf("second run must be a no-op: created=%d sent=%d", len(notes.created), len(m.sent))
	}
}

func TestRunDailyEmailFailureLeavesNotification(t *testing.T) {
	st := &fakeStore{due: []DueRole{dueRole(nil)}}
	notes := &fakeNotifier{}
	m := &fakeMailer{err: errors.New("smtp down")}
	svc := newService(st, notes, m, true, "https://app.example", func() time.Time { return sweepNow })

	svc.RunDaily(context.Background())

	if len(notes.created) != 1 || notes.marked != 0 {
		t.Fatalf("created=%d marked=%d, want the notification without email_sent_at", len(notes.created), notes.marked)
	}
}

func TestUpcoming(t *testing.T) {
	london := "Europe/London"
	st := &fakeStore{
		tz:   &london,
		lead: 4,
		roles: []Role{
			{JobID: jobA, Title: "Senior Software Engineer", Company: "Ledgerline", StartDate: d("2024-03-01"), Months: []int{1, 7}},
		},
		lastEnd:      map[uuid.UUID]*types.Date{},
		recentPacket: map[uuid.UUID]bool{},
	}
	svc := newService(st, &fakeNotifier{}, &fakeMailer{}, true, "https://app.example", time.Now)

	out, err := svc.Upcoming(context.Background(), uuid.New(), sweepNow)
	if err != nil {
		t.Fatalf("Upcoming: %v", err)
	}
	if out.LeadWeeks != 4 || out.Discovery == nil || len(out.Upcoming) != 1 {
		t.Fatalf("unexpected result %+v", out)
	}
	u := out.Upcoming[0]
	if u.ReviewDate.String() != "2027-01-01" || u.Exact || u.Label != "January review" {
		t.Errorf("review = %s exact=%v label=%q", u.ReviewDate, u.Exact, u.Label)
	}
	if u.ReminderFrom.String() != "2026-12-04" || !u.InWindow || u.DaysUntil != 28 {
		t.Errorf("window from=%s in=%v days=%d", u.ReminderFrom, u.InWindow, u.DaysUntil)
	}
	if u.Prefill.From.String() != "2026-07-01" || u.Prefill.Basis != BasisPreviousReview || u.Prefill.Capped {
		t.Errorf("prefill = %+v", u.Prefill)
	}
	want := "/packets/new?basis=previous_review&from=2026-07-01&review=2027-01-01&role=" + jobA.String() + "&source=review"
	if u.PacketPath != want {
		t.Errorf("packet path = %q, want %q", u.PacketPath, want)
	}
}

func TestUpcomingExactAddsFlag(t *testing.T) {
	st := &fakeStore{
		lead: 4,
		roles: []Role{
			{JobID: jobA, StartDate: d("2024-03-01"), Months: []int{1}, NextDate: dp("2027-01-20")},
		},
	}
	svc := newService(st, &fakeNotifier{}, &fakeMailer{}, true, "", time.Now)
	out, err := svc.Upcoming(context.Background(), uuid.New(), sweepNow)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.Upcoming[0].PacketPath, "exact=1") {
		t.Errorf("exact review path should carry exact=1: %s", out.Upcoming[0].PacketPath)
	}
	// Previous review is 1 January 2026 (the month before today), not a date
	// after today.
	if got := out.Upcoming[0].Prefill.From.String(); got != "2026-01-01" {
		t.Errorf("prefill from = %s, want 2026-01-01", got)
	}
}

func TestPreviousReviewUsesPastExactDate(t *testing.T) {
	role := Role{Months: []int{1, 7}, NextDate: dp("2026-10-15")}
	got := previousReview(role, d("2027-01-01"), d("2026-12-04"))
	if got == nil || got.String() != "2026-10-15" {
		t.Errorf("got %v, want the past exact date 2026-10-15", got)
	}
}
