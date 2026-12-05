package review

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/trackmycareer/app/internal/notification"
	"github.com/trackmycareer/app/pkg/types"
)

const (
	dbTimeout    = 10 * time.Second
	sweepTimeout = 60 * time.Second
)

// Role is a current role with review reminders on.
type Role struct {
	JobID     uuid.UUID
	Title     string
	Company   string
	StartDate types.Date
	Months    []int
	NextDate  *types.Date
}

// DueRole is a role from the daily sweep with what the reminder needs.
type DueRole struct {
	Role
	UserID       uuid.UUID
	Email        string
	Name         string
	Timezone     *string
	LeadWeeks    int
	ChannelEmail bool
	ChannelInApp bool
}

// Discovery is a current role that could have review months but has none.
type Discovery struct {
	JobID    uuid.UUID `json:"job_id"`
	JobTitle string    `json:"job_title"`
	Company  string    `json:"company"`
}

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func toInts(in []int16) []int {
	out := make([]int, len(in))
	for i, m := range in {
		out[i] = int(m)
	}
	return out
}

// UserContext returns the user's stored zone and review lead time.
func (r *Repository) UserContext(ctx context.Context, userID uuid.UUID) (*string, int, error) {
	ctx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()
	var (
		tz   *string
		lead int
	)
	err := r.pool.QueryRow(ctx,
		`SELECT u.timezone, COALESCE(rp.review_lead_weeks, $2)
		FROM users u
		LEFT JOIN reminder_preferences rp ON rp.user_id = u.id
		WHERE u.id = $1`,
		userID, notification.DefaultReviewLeadWeeks,
	).Scan(&tz, &lead)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, notification.DefaultReviewLeadWeeks, nil
		}
		return nil, 0, fmt.Errorf("reading review settings: %w", err)
	}
	return tz, lead, nil
}

// ListForUser returns the user's current roles with review reminders on.
func (r *Repository) ListForUser(ctx context.Context, userID uuid.UUID) ([]Role, error) {
	ctx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()
	rows, err := r.pool.Query(ctx,
		`SELECT id, title, company, start_date, review_months, review_next_date
		FROM jobs
		WHERE user_id = $1 AND end_date IS NULL AND review_reminders
		ORDER BY start_date DESC, created_at DESC`,
		userID,
	)
	if err != nil {
		return nil, fmt.Errorf("listing review roles: %w", err)
	}
	defer rows.Close()

	var out []Role
	for rows.Next() {
		var (
			role   Role
			months []int16
		)
		if err := rows.Scan(&role.JobID, &role.Title, &role.Company, &role.StartDate, &months, &role.NextDate); err != nil {
			return nil, fmt.Errorf("scanning review role: %w", err)
		}
		role.Months = toInts(months)
		out = append(out, role)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating review roles: %w", err)
	}
	return out, nil
}

// ListDiscovery returns current full or part time roles with no review cycle
// whose prompt has not been dismissed.
func (r *Repository) ListDiscovery(ctx context.Context, userID uuid.UUID) ([]Discovery, error) {
	ctx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()
	rows, err := r.pool.Query(ctx,
		`SELECT id, title, company
		FROM jobs
		WHERE user_id = $1
			AND end_date IS NULL
			AND employment_type IN ('full_time', 'part_time')
			AND NOT review_reminders
			AND cardinality(review_months) = 0
			AND review_discovery_dismissed_at IS NULL
		ORDER BY start_date DESC, created_at DESC`,
		userID,
	)
	if err != nil {
		return nil, fmt.Errorf("listing review discovery roles: %w", err)
	}
	defer rows.Close()

	var out []Discovery
	for rows.Next() {
		var d Discovery
		if err := rows.Scan(&d.JobID, &d.JobTitle, &d.Company); err != nil {
			return nil, fmt.Errorf("scanning review discovery role: %w", err)
		}
		out = append(out, d)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating review discovery roles: %w", err)
	}
	return out, nil
}

// ListDue returns every current role with reminders on for a verified user.
func (r *Repository) ListDue(ctx context.Context) ([]DueRole, error) {
	ctx, cancel := context.WithTimeout(ctx, sweepTimeout)
	defer cancel()
	rows, err := r.pool.Query(ctx,
		`SELECT j.id, j.title, j.company, j.start_date, j.review_months, j.review_next_date,
			j.user_id, u.email, u.name, u.timezone,
			COALESCE(rp.review_lead_weeks, $1),
			COALESCE(rp.channel_email, TRUE),
			COALESCE(rp.channel_in_app, TRUE)
		FROM jobs j
		JOIN users u ON u.id = j.user_id
		LEFT JOIN reminder_preferences rp ON rp.user_id = j.user_id
		WHERE j.review_reminders AND j.end_date IS NULL AND u.email_verified = TRUE`,
		notification.DefaultReviewLeadWeeks,
	)
	if err != nil {
		return nil, fmt.Errorf("listing due reviews: %w", err)
	}
	defer rows.Close()

	var out []DueRole
	for rows.Next() {
		var (
			d      DueRole
			months []int16
		)
		if err := rows.Scan(&d.JobID, &d.Title, &d.Company, &d.StartDate, &months, &d.NextDate,
			&d.UserID, &d.Email, &d.Name, &d.Timezone,
			&d.LeadWeeks, &d.ChannelEmail, &d.ChannelInApp); err != nil {
			return nil, fmt.Errorf("scanning due review: %w", err)
		}
		d.Months = toInts(months)
		out = append(out, d)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating due reviews: %w", err)
	}
	return out, nil
}

// LastRolePacketEnd returns the latest period end of the user's packets for
// this role, or nil when there are none.
func (r *Repository) LastRolePacketEnd(ctx context.Context, userID, jobID uuid.UUID) (*types.Date, error) {
	ctx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()
	var end *types.Date
	err := r.pool.QueryRow(ctx,
		`SELECT MAX(period_end) FROM review_packets WHERE user_id = $1 AND role_job_id = $2`,
		userID, jobID,
	).Scan(&end)
	if err != nil {
		return nil, fmt.Errorf("reading last role packet: %w", err)
	}
	if end != nil && end.IsZero() {
		return nil, nil
	}
	return end, nil
}

// RecentRolePacket reports whether a packet for this role was saved since.
func (r *Repository) RecentRolePacket(ctx context.Context, userID, jobID uuid.UUID, since time.Time) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()
	var exists bool
	err := r.pool.QueryRow(ctx,
		`SELECT EXISTS (
			SELECT 1 FROM review_packets
			WHERE user_id = $1 AND role_job_id = $2 AND updated_at >= $3
		)`,
		userID, jobID, since,
	).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("checking recent role packet: %w", err)
	}
	return exists, nil
}

// RecentReviewNotification reports whether a review reminder for this role
// was created since. It stops a second reminder when the months or date are
// edited inside the reminder window.
func (r *Repository) RecentReviewNotification(ctx context.Context, jobID uuid.UUID, since time.Time) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()
	var exists bool
	err := r.pool.QueryRow(ctx,
		`SELECT EXISTS (
			SELECT 1 FROM notifications
			WHERE related_job_id = $1 AND type = $2 AND created_at >= $3
		)`,
		jobID, notification.TypeReviewUpcoming, since,
	).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("checking recent review notification: %w", err)
	}
	return exists, nil
}
