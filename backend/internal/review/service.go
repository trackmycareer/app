package review

import (
	"context"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/trackmycareer/app/internal/mailer"
	"github.com/trackmycareer/app/internal/notification"
	"github.com/trackmycareer/app/pkg/types"
)

const (
	// recentPacketWindow: a packet saved for the role this recently means the
	// user has already prepared, so no reminder or card.
	recentPacketWindow = 42 * 24 * time.Hour
	// recentNotificationWindow stops a second reminder when the review months
	// or date are edited inside the reminder window.
	recentNotificationWindow = 21 * 24 * time.Hour
)

// store is what the service needs from the database. *Repository satisfies it.
type store interface {
	UserContext(ctx context.Context, userID uuid.UUID) (*string, int, error)
	ListForUser(ctx context.Context, userID uuid.UUID) ([]Role, error)
	ListDiscovery(ctx context.Context, userID uuid.UUID) ([]Discovery, error)
	ListDue(ctx context.Context) ([]DueRole, error)
	LastRolePacketEnd(ctx context.Context, userID, jobID uuid.UUID) (*types.Date, error)
	RecentRolePacket(ctx context.Context, userID, jobID uuid.UUID, since time.Time) (bool, error)
	RecentReviewNotification(ctx context.Context, jobID uuid.UUID, since time.Time) (bool, error)
}

// notifier is the slice of notification.Repository the sweep uses.
type notifier interface {
	Create(ctx context.Context, n *notification.Notification) (bool, error)
	MarkEmailSent(ctx context.Context, id uuid.UUID) error
}

type reviewMailer interface {
	SendReviewReminder(to, name string, data mailer.ReviewReminderData) error
}

// UpcomingReview is one current role's next review, as the packets page and
// the weekly prompt email show it.
type UpcomingReview struct {
	JobID        uuid.UUID  `json:"job_id"`
	JobTitle     string     `json:"job_title"`
	Company      string     `json:"company"`
	ReviewDate   types.Date `json:"review_date"`
	Exact        bool       `json:"exact"`
	Label        string     `json:"label"`
	ReminderFrom types.Date `json:"reminder_from"`
	InWindow     bool       `json:"in_window"`
	DaysUntil    int        `json:"days_until"`
	RecentPacket bool       `json:"recent_packet"`
	Prefill      Prefill    `json:"prefill"`
	PacketPath   string     `json:"packet_path"`
}

// Upcoming is the GET /reviews/upcoming response.
type Upcoming struct {
	LeadWeeks int              `json:"lead_weeks"`
	Upcoming  []UpcomingReview `json:"upcoming"`
	Discovery []Discovery      `json:"discovery"`
}

type Service struct {
	repo         store
	notes        notifier
	mailer       reviewMailer
	emailEnabled bool
	frontendURL  string
	now          func() time.Time
}

func NewService(repo *Repository, notes *notification.Repository, m mailer.Mailer, emailEnabled bool, frontendURL string) *Service {
	return newService(repo, notes, m, emailEnabled, frontendURL, time.Now)
}

func newService(repo store, notes notifier, m reviewMailer, emailEnabled bool, frontendURL string, now func() time.Time) *Service {
	return &Service{
		repo:         repo,
		notes:        notes,
		mailer:       m,
		emailEnabled: emailEnabled,
		frontendURL:  strings.TrimRight(frontendURL, "/"),
		now:          now,
	}
}

// Upcoming lists the next review for each current role with reminders on,
// plus roles that could have review months but have none.
func (s *Service) Upcoming(ctx context.Context, userID uuid.UUID, now time.Time) (Upcoming, error) {
	tz, lead, err := s.repo.UserContext(ctx, userID)
	if err != nil {
		return Upcoming{}, err
	}
	today := types.DateIn(now, types.LocationOrUTC(tz))

	roles, err := s.repo.ListForUser(ctx, userID)
	if err != nil {
		return Upcoming{}, err
	}

	out := Upcoming{LeadWeeks: lead, Upcoming: []UpcomingReview{}, Discovery: []Discovery{}}
	for _, role := range roles {
		occ, exact, ok := NextOccurrence(role.Months, role.NextDate, today)
		if !ok {
			continue
		}
		lastEnd, err := s.repo.LastRolePacketEnd(ctx, userID, role.JobID)
		if err != nil {
			return Upcoming{}, err
		}
		recent, err := s.repo.RecentRolePacket(ctx, userID, role.JobID, now.Add(-recentPacketWindow))
		if err != nil {
			return Upcoming{}, err
		}
		out.Upcoming = append(out.Upcoming, buildUpcoming(role, occ, exact, today, lead, lastEnd, recent))
	}

	discovery, err := s.repo.ListDiscovery(ctx, userID)
	if err != nil {
		return Upcoming{}, err
	}
	if discovery != nil {
		out.Discovery = discovery
	}
	return out, nil
}

func buildUpcoming(role Role, occ types.Date, exact bool, today types.Date, lead int, lastEnd *types.Date, recent bool) UpcomingReview {
	from := ReminderFrom(occ, lead)
	prefill := SuggestPeriod(role.StartDate, lastEnd, previousReview(role, occ, today), today)
	return UpcomingReview{
		JobID:        role.JobID,
		JobTitle:     role.Title,
		Company:      role.Company,
		ReviewDate:   occ,
		Exact:        exact,
		Label:        MonthLabel(occ),
		ReminderFrom: from,
		// The card stays up on the review day itself; the reminder does not
		// fire that day (see RunDaily).
		InWindow:     !today.Before(from.Time) && !today.After(occ.Time),
		DaysUntil:    daysBetween(today, occ),
		RecentPacket: recent,
		Prefill:      prefill,
		PacketPath:   PacketPath(role.JobID, prefill, occ, exact),
	}
}

// previousReview is the review before the upcoming one, and never later than
// today, so a packet period cannot start in the future. A past exact date
// counts as a review when it is later than the month occurrence.
func previousReview(role Role, occ, today types.Date) *types.Date {
	before := occ
	if today.Before(occ.Time) {
		before = today
	}
	prev, ok := PreviousOccurrence(role.Months, before)
	if role.NextDate != nil && !role.NextDate.IsZero() && role.NextDate.Before(before.Time) &&
		(!ok || role.NextDate.After(prev.Time)) {
		d := *role.NextDate
		return &d
	}
	if !ok {
		return nil
	}
	return &prev
}

// PacketPath is the in-app builder link for a review. "to" is left out on
// purpose, so a link opened two weeks later still runs to that day.
func PacketPath(jobID uuid.UUID, p Prefill, occ types.Date, exact bool) string {
	q := url.Values{
		"role":   {jobID.String()},
		"from":   {p.From.String()},
		"source": {"review"},
		"basis":  {p.Basis},
		"review": {occ.String()},
	}
	if exact {
		q.Set("exact", "1")
	}
	return "/packets/new?" + q.Encode()
}

// RunDaily creates review reminders for roles whose reminder window opens
// today or is open, and emails them when the email channel is on. Each is
// guarded by a dedup key, so a re-run is a no-op.
func (s *Service) RunDaily(ctx context.Context) {
	due, err := s.repo.ListDue(ctx)
	if err != nil {
		slog.Error("review reminders: listing due roles failed", "error", err)
		return
	}

	now := s.now().UTC()
	var created, emailed, failed int
	for _, d := range due {
		ok, mailed, err := s.remind(ctx, d, now)
		if err != nil {
			slog.Error("review reminders: role failed", "job_id", d.JobID, "error", err)
			failed++
			continue
		}
		if ok {
			created++
		}
		if mailed {
			emailed++
		}
	}
	slog.Info("review reminders run complete", "created", created, "emailed", emailed, "failed", failed)
}

// remind handles one role. It reports whether a notification was created and
// whether an email went out.
func (s *Service) remind(ctx context.Context, d DueRole, now time.Time) (bool, bool, error) {
	today := types.DateIn(now, types.LocationOrUTC(d.Timezone))
	occ, exact, ok := NextOccurrence(d.Months, d.NextDate, today)
	if !ok {
		return false, false, nil
	}
	if today.Before(ReminderFrom(occ, d.LeadWeeks).Time) || !today.Before(occ.Time) {
		return false, false, nil
	}

	recentPacket, err := s.repo.RecentRolePacket(ctx, d.UserID, d.JobID, now.Add(-recentPacketWindow))
	if err != nil {
		return false, false, err
	}
	if recentPacket {
		return false, false, nil
	}
	recentNote, err := s.repo.RecentReviewNotification(ctx, d.JobID, now.Add(-recentNotificationWindow))
	if err != nil {
		return false, false, err
	}
	if recentNote {
		return false, false, nil
	}

	lastEnd, err := s.repo.LastRolePacketEnd(ctx, d.UserID, d.JobID)
	if err != nil {
		return false, false, err
	}
	prefill := SuggestPeriod(d.StartDate, lastEnd, previousReview(d.Role, occ, today), today)
	link := PacketPath(d.JobID, prefill, occ, exact)
	label := MonthLabel(occ)
	relative := RelativePhrase(daysBetween(today, occ))
	jobID := d.JobID
	dedupKey := fmt.Sprintf("review:%s:%s", d.JobID, occ.String())

	n := &notification.Notification{
		UserID:          d.UserID,
		Type:            notification.TypeReviewUpcoming,
		Title:           fmt.Sprintf("Your %s is %s", label, relative),
		Body:            fmt.Sprintf("Start your packet for %s, %s.", d.Title, d.Company),
		RelatedJobID:    &jobID,
		Link:            &link,
		DedupKey:        &dedupKey,
		ReminderForDate: &occ,
	}
	if !d.ChannelInApp {
		// Keep the dedup anchor but do not show it as unread, as for renewals.
		n.ReadAt = &now
	}

	wasCreated, err := s.notes.Create(ctx, n)
	if err != nil {
		return false, false, err
	}
	if !wasCreated || !s.emailEnabled || !d.ChannelEmail {
		return wasCreated, false, nil
	}

	data := mailer.ReviewReminderData{
		Label:       label,
		Company:     d.Company,
		JobTitle:    d.Title,
		ReviewDate:  BritishDate(occ),
		Relative:    relative,
		PacketURL:   s.frontendURL + link,
		SettingsURL: s.frontendURL + "/profile#reminders",
		JobURL:      s.frontendURL + "/jobs/" + d.JobID.String() + "/edit#performance-reviews",
	}
	if err := s.mailer.SendReviewReminder(d.Email, d.Name, data); err != nil {
		return true, false, fmt.Errorf("sending review reminder: %w", err)
	}
	if err := s.notes.MarkEmailSent(ctx, n.ID); err != nil {
		slog.Error("review reminders: marking email sent failed", "notification_id", n.ID, "error", err)
	}
	return true, true, nil
}
