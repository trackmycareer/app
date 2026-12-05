package weeklyprompt

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/trackmycareer/app/pkg/types"
)

const (
	dbTimeout    = 10 * time.Second
	sweepTimeout = 60 * time.Second
	// maxWinTimes bounds the eight week scan for a user who logs a great many
	// wins; a week only needs one to count.
	maxWinTimes = 5000
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

const prefColumns = `enabled, weekday, slot, enabled_at, paused_at, unanswered_count,
	card_dismissed_week, offer_dismissed_at`

func scanPrefs(row pgx.Row, extra ...any) (Preferences, error) {
	var p Preferences
	dest := append(extra,
		&p.Enabled, &p.Weekday, &p.Slot, &p.EnabledAt, &p.PausedAt, &p.UnansweredCount,
		&p.CardDismissedWeek, &p.OfferDismissedAt,
	)
	err := row.Scan(dest...)
	return p, err
}

// Get returns the stored row, or defaults and false when there is none.
func (r *Repository) Get(ctx context.Context, userID uuid.UUID) (Preferences, bool, error) {
	ctx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()
	p, err := scanPrefs(r.pool.QueryRow(ctx,
		`SELECT `+prefColumns+` FROM weekly_prompt_preferences WHERE user_id = $1`, userID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return DefaultPreferences(), false, nil
		}
		return Preferences{}, false, fmt.Errorf("reading weekly prompt preferences: %w", err)
	}
	return p, true, nil
}

// SaveSettings writes the user editable settings. Turning on from off stamps
// enabled_at, clears the pause and resets the unanswered count; turning off
// clears the pause. Deciding "from off" in SQL, against the row being
// updated, keeps this correct when two requests race.
func (r *Repository) SaveSettings(ctx context.Context, userID uuid.UUID, enabled bool, weekday int, slot string) error {
	ctx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()
	_, err := r.pool.Exec(ctx,
		`INSERT INTO weekly_prompt_preferences AS p
			(user_id, enabled, weekday, slot, enabled_at, paused_at, unanswered_count)
		VALUES ($1, $2, $3, $4, CASE WHEN $2 THEN NOW() END, NULL, 0)
		ON CONFLICT (user_id) DO UPDATE SET
			enabled = EXCLUDED.enabled,
			weekday = EXCLUDED.weekday,
			slot = EXCLUDED.slot,
			enabled_at = CASE WHEN EXCLUDED.enabled AND NOT p.enabled THEN NOW() ELSE p.enabled_at END,
			paused_at = CASE WHEN EXCLUDED.enabled AND p.enabled THEN p.paused_at ELSE NULL END,
			unanswered_count = CASE WHEN EXCLUDED.enabled AND NOT p.enabled THEN 0 ELSE p.unanswered_count END,
			updated_at = NOW()`,
		userID, enabled, weekday, slot,
	)
	if err != nil {
		return fmt.Errorf("saving weekly prompt settings: %w", err)
	}
	return nil
}

// Activate turns the prompt on and clears any pause, resetting the counter.
// An already active prompt is left untouched, so repeating it is harmless.
func (r *Repository) Activate(ctx context.Context, userID uuid.UUID) error {
	ctx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()
	_, err := r.pool.Exec(ctx,
		`INSERT INTO weekly_prompt_preferences AS p (user_id, enabled, enabled_at)
		VALUES ($1, TRUE, NOW())
		ON CONFLICT (user_id) DO UPDATE SET
			enabled = TRUE, paused_at = NULL, unanswered_count = 0,
			enabled_at = NOW(), updated_at = NOW()
		WHERE NOT p.enabled OR p.paused_at IS NOT NULL`,
		userID,
	)
	if err != nil {
		return fmt.Errorf("activating weekly prompt: %w", err)
	}
	return nil
}

// TurnOff switches the prompt off and clears any pause.
func (r *Repository) TurnOff(ctx context.Context, userID uuid.UUID) error {
	ctx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()
	_, err := r.pool.Exec(ctx,
		`UPDATE weekly_prompt_preferences
		SET enabled = FALSE, paused_at = NULL, updated_at = NOW()
		WHERE user_id = $1 AND enabled`,
		userID,
	)
	if err != nil {
		return fmt.Errorf("turning off weekly prompt: %w", err)
	}
	return nil
}

// Pause pauses an enabled, unpaused prompt.
func (r *Repository) Pause(ctx context.Context, userID uuid.UUID, at time.Time) error {
	ctx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()
	_, err := r.pool.Exec(ctx,
		`UPDATE weekly_prompt_preferences
		SET paused_at = $2, updated_at = NOW()
		WHERE user_id = $1 AND enabled AND paused_at IS NULL`,
		userID, at,
	)
	if err != nil {
		return fmt.Errorf("pausing weekly prompt: %w", err)
	}
	return nil
}

func (r *Repository) SetUnanswered(ctx context.Context, userID uuid.UUID, n int) error {
	ctx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()
	_, err := r.pool.Exec(ctx,
		`UPDATE weekly_prompt_preferences SET unanswered_count = $2, updated_at = NOW() WHERE user_id = $1`,
		userID, n)
	if err != nil {
		return fmt.Errorf("setting unanswered count: %w", err)
	}
	return nil
}

func (r *Repository) IncrementUnanswered(ctx context.Context, userID uuid.UUID) error {
	ctx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()
	_, err := r.pool.Exec(ctx,
		`UPDATE weekly_prompt_preferences
		SET unanswered_count = LEAST(unanswered_count + 1, 32767), updated_at = NOW()
		WHERE user_id = $1`,
		userID)
	if err != nil {
		return fmt.Errorf("incrementing unanswered count: %w", err)
	}
	return nil
}

// DismissCard hides the dashboard card for the given local week.
func (r *Repository) DismissCard(ctx context.Context, userID uuid.UUID, week types.Date) error {
	ctx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()
	_, err := r.pool.Exec(ctx,
		`INSERT INTO weekly_prompt_preferences (user_id, card_dismissed_week)
		VALUES ($1, $2)
		ON CONFLICT (user_id) DO UPDATE SET card_dismissed_week = EXCLUDED.card_dismissed_week, updated_at = NOW()`,
		userID, week)
	if err != nil {
		return fmt.Errorf("dismissing weekly prompt card: %w", err)
	}
	return nil
}

// DismissOffer stops the wins list offering the prompt.
func (r *Repository) DismissOffer(ctx context.Context, userID uuid.UUID) error {
	ctx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()
	_, err := r.pool.Exec(ctx,
		`INSERT INTO weekly_prompt_preferences AS p (user_id, offer_dismissed_at)
		VALUES ($1, NOW())
		ON CONFLICT (user_id) DO UPDATE SET
			offer_dismissed_at = COALESCE(p.offer_dismissed_at, NOW()), updated_at = NOW()`,
		userID)
	if err != nil {
		return fmt.Errorf("dismissing weekly prompt offer: %w", err)
	}
	return nil
}

// ListActive returns every user with the prompt on and not paused.
func (r *Repository) ListActive(ctx context.Context) ([]ActiveUser, error) {
	ctx, cancel := context.WithTimeout(ctx, sweepTimeout)
	defer cancel()
	rows, err := r.pool.Query(ctx,
		`SELECT p.user_id, u.email, u.name, u.email_verified, u.timezone,
			p.enabled, p.weekday, p.slot, p.enabled_at, p.paused_at, p.unanswered_count,
			p.card_dismissed_week, p.offer_dismissed_at
		FROM weekly_prompt_preferences p
		JOIN users u ON u.id = p.user_id
		WHERE p.enabled AND p.paused_at IS NULL`)
	if err != nil {
		return nil, fmt.Errorf("listing active weekly prompts: %w", err)
	}
	defer rows.Close()

	var out []ActiveUser
	for rows.Next() {
		var a ActiveUser
		p, err := scanPrefs(rows, &a.UserID, &a.Email, &a.Name, &a.EmailVerified, &a.Timezone)
		if err != nil {
			return nil, fmt.Errorf("scanning active weekly prompt: %w", err)
		}
		a.Prefs = p
		out = append(out, a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating active weekly prompts: %w", err)
	}
	return out, nil
}

// ClaimSend inserts this week's send row. claimed is false when a row for
// the week already exists, which is what makes the sweep send at most once.
func (r *Repository) ClaimSend(ctx context.Context, userID uuid.UUID, weekStart types.Date, kind, status string) (uuid.UUID, bool, error) {
	ctx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()
	var id uuid.UUID
	err := r.pool.QueryRow(ctx,
		`INSERT INTO weekly_prompt_sends (user_id, week_start, kind, status)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (user_id, week_start) DO NOTHING
		RETURNING id`,
		userID, weekStart, kind, status,
	).Scan(&id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil, false, nil
		}
		return uuid.Nil, false, fmt.Errorf("claiming weekly prompt send: %w", err)
	}
	return id, true, nil
}

// RetryFailedSend re-claims this week's row if its send failed and it has
// only been tried once. A row left at "claimed" (the process died mid send)
// is never retried: at most once is the right trade for a nudge.
func (r *Repository) RetryFailedSend(ctx context.Context, userID uuid.UUID, weekStart types.Date) (uuid.UUID, string, bool, error) {
	ctx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()
	var (
		id   uuid.UUID
		kind string
	)
	err := r.pool.QueryRow(ctx,
		`UPDATE weekly_prompt_sends
		SET status = 'claimed', attempts = attempts + 1, claimed_at = NOW()
		WHERE user_id = $1 AND week_start = $2 AND status = 'failed' AND attempts < 2
		RETURNING id, kind`,
		userID, weekStart,
	).Scan(&id, &kind)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil, "", false, nil
		}
		return uuid.Nil, "", false, fmt.Errorf("retrying weekly prompt send: %w", err)
	}
	return id, kind, true, nil
}

// MarkSend records the outcome of a claimed send.
func (r *Repository) MarkSend(ctx context.Context, id uuid.UUID, status string) error {
	ctx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()
	_, err := r.pool.Exec(ctx,
		`UPDATE weekly_prompt_sends
		SET status = $2::text,
			sent_at = CASE WHEN $2::text = 'sent' THEN NOW() ELSE sent_at END
		WHERE id = $1`,
		id, status)
	if err != nil {
		return fmt.Errorf("marking weekly prompt send: %w", err)
	}
	return nil
}

// LastSentPrompt returns when the last prompt email went out, or nil.
func (r *Repository) LastSentPrompt(ctx context.Context, userID uuid.UUID) (*time.Time, error) {
	ctx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()
	var at *time.Time
	err := r.pool.QueryRow(ctx,
		`SELECT sent_at FROM weekly_prompt_sends
		WHERE user_id = $1 AND kind = 'prompt' AND status = 'sent' AND sent_at IS NOT NULL
		ORDER BY sent_at DESC LIMIT 1`,
		userID,
	).Scan(&at)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("reading last weekly prompt: %w", err)
	}
	return at, nil
}

// WinCreatedSince reports whether the user logged a win at or after since.
func (r *Repository) WinCreatedSince(ctx context.Context, userID uuid.UUID, since time.Time) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()
	var exists bool
	err := r.pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM wins WHERE user_id = $1 AND created_at >= $2)`,
		userID, since,
	).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("checking recent wins: %w", err)
	}
	return exists, nil
}

// WinCreatedTimes returns when the user's wins since the given instant were
// logged, for bucketing into local weeks.
func (r *Repository) WinCreatedTimes(ctx context.Context, userID uuid.UUID, since time.Time) ([]time.Time, error) {
	ctx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()
	rows, err := r.pool.Query(ctx,
		`SELECT created_at FROM wins
		WHERE user_id = $1 AND created_at >= $2
		ORDER BY created_at DESC
		LIMIT $3`,
		userID, since, maxWinTimes,
	)
	if err != nil {
		return nil, fmt.Errorf("listing win times: %w", err)
	}
	defer rows.Close()

	var out []time.Time
	for rows.Next() {
		var t time.Time
		if err := rows.Scan(&t); err != nil {
			return nil, fmt.Errorf("scanning win time: %w", err)
		}
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating win times: %w", err)
	}
	return out, nil
}

// WinCountUpTo counts the user's wins, stopping at limit.
func (r *Repository) WinCountUpTo(ctx context.Context, userID uuid.UUID, limit int) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()
	var n int
	err := r.pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM (SELECT 1 FROM wins WHERE user_id = $1 LIMIT $2) w`,
		userID, limit,
	).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("counting wins: %w", err)
	}
	return n, nil
}

// CertExpiringSoon returns the passed certificate that expires soonest within
// the next days, or nil.
func (r *Repository) CertExpiringSoon(ctx context.Context, userID uuid.UUID, today types.Date, days int) (*CertDue, error) {
	ctx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()
	var c CertDue
	err := r.pool.QueryRow(ctx,
		`SELECT id, name, expiry_date FROM certifications
		WHERE user_id = $1 AND status = 'passed' AND expiry_date IS NOT NULL
			AND expiry_date >= $2 AND expiry_date <= $3
		ORDER BY expiry_date, name
		LIMIT 1`,
		userID, today, types.NewDate(today.AddDate(0, 0, days)),
	).Scan(&c.ID, &c.Name, &c.ExpiryDate)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("finding expiring certificate: %w", err)
	}
	return &c, nil
}
