package win

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/trackmycareer/app/internal/tag"
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

// selectFrom reads wins with their linked role. The join also matches on
// user_id so a win can never surface a role belonging to someone else, even if
// a bad link were ever written.
const selectFrom = `SELECT w.id, w.user_id, w.title, w.description, w.occurred_on, w.category,
		w.job_id, j.id, j.title, j.company,
		w.saving_minor, w.saving_currency, w.saving_period,
		w.created_at, w.updated_at
	FROM wins w
	LEFT JOIN jobs j ON j.id = w.job_id AND j.user_id = w.user_id`

func scanWin(row pgx.Row, w *Win) error {
	var (
		jobID      *uuid.UUID
		jobTitle   *string
		jobCompany *string
	)
	if err := row.Scan(
		&w.ID, &w.UserID, &w.Title, &w.Description, &w.OccurredOn, &w.Category,
		&w.JobID, &jobID, &jobTitle, &jobCompany,
		&w.SavingMinor, &w.SavingCurrency, &w.SavingPeriod,
		&w.CreatedAt, &w.UpdatedAt,
	); err != nil {
		return err
	}
	w.Job = nil
	if jobID != nil && jobTitle != nil && jobCompany != nil {
		w.Job = &JobSummary{ID: *jobID, Title: *jobTitle, Company: *jobCompany}
	}
	return nil
}

func (r *Repository) List(ctx context.Context, userID uuid.UUID, params ListParams) ([]Win, int, error) {
	args := []any{userID}
	where := `WHERE w.user_id = $1`
	argIdx := 2

	if params.Search != "" {
		where += fmt.Sprintf(` AND (w.title ILIKE $%d OR w.description ILIKE $%d)`, argIdx, argIdx)
		args = append(args, "%"+params.Search+"%")
		argIdx++
	}

	if params.Category != "" {
		where += fmt.Sprintf(` AND w.category = $%d`, argIdx)
		args = append(args, params.Category)
		argIdx++
	}

	if params.TagID != "" {
		tagUUID, err := uuid.Parse(params.TagID)
		if err != nil {
			return nil, 0, fmt.Errorf("invalid tag_id: %w", err)
		}
		where += fmt.Sprintf(` AND EXISTS (SELECT 1 FROM win_tags wt WHERE wt.win_id = w.id AND wt.tag_id = $%d)`, argIdx)
		args = append(args, tagUUID)
		argIdx++
	}

	if params.NoJob {
		where += ` AND w.job_id IS NULL`
	} else if params.JobID != nil {
		where += fmt.Sprintf(` AND w.job_id = $%d`, argIdx)
		args = append(args, *params.JobID)
		argIdx++
	}

	if params.From != "" {
		where += fmt.Sprintf(` AND w.occurred_on >= $%d`, argIdx)
		args = append(args, params.From)
		argIdx++
	}

	if params.To != "" {
		where += fmt.Sprintf(` AND w.occurred_on <= $%d`, argIdx)
		args = append(args, params.To)
		argIdx++
	}

	// Count total
	var total int
	countQuery := `SELECT COUNT(*) FROM wins w ` + where
	if err := r.pool.QueryRow(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("counting wins: %w", err)
	}

	// Apply pagination
	limit := params.Limit
	if limit <= 0 {
		limit = 50
	}

	query := fmt.Sprintf(
		`%s %s ORDER BY w.occurred_on DESC, w.created_at DESC LIMIT $%d OFFSET $%d`,
		selectFrom, where, argIdx, argIdx+1,
	)
	args = append(args, limit, params.Offset)

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("listing wins: %w", err)
	}
	defer rows.Close()

	var wins []Win
	var winIDs []uuid.UUID
	for rows.Next() {
		var w Win
		if err := scanWin(rows, &w); err != nil {
			return nil, 0, fmt.Errorf("scanning win: %w", err)
		}
		w.Tags = []tag.Tag{}
		wins = append(wins, w)
		winIDs = append(winIDs, w.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterating wins: %w", err)
	}

	// Load tags for all wins in one query
	if len(winIDs) > 0 {
		if err := r.loadTagsForWins(ctx, wins, winIDs); err != nil {
			return nil, 0, err
		}
	}

	return wins, total, nil
}

func (r *Repository) GetByID(ctx context.Context, userID, winID uuid.UUID) (Win, error) {
	var w Win
	err := scanWin(r.pool.QueryRow(ctx,
		selectFrom+` WHERE w.id = $1 AND w.user_id = $2`,
		winID, userID,
	), &w)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Win{}, fmt.Errorf("win not found")
		}
		return Win{}, fmt.Errorf("querying win: %w", err)
	}

	tags, err := r.getTagsForWin(ctx, winID)
	if err != nil {
		return Win{}, err
	}
	w.Tags = tags

	return w, nil
}

func (r *Repository) Create(ctx context.Context, w *Win, tagIDs []uuid.UUID) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("beginning transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	// The EXISTS guard stops a win being linked to another user's role, which
	// the foreign key alone would allow. A NULL job_id skips the guard.
	err = tx.QueryRow(ctx,
		`INSERT INTO wins (id, user_id, title, description, occurred_on, category,
			job_id, saving_minor, saving_currency, saving_period)
		SELECT $1, $2, $3, $4, $5, $6, $7, $8, $9, $10
		WHERE $7::uuid IS NULL OR EXISTS (SELECT 1 FROM jobs WHERE id = $7 AND user_id = $2)
		RETURNING created_at, updated_at`,
		w.ID, w.UserID, w.Title, w.Description, w.OccurredOn, w.Category,
		w.JobID, w.SavingMinor, w.SavingCurrency, w.SavingPeriod,
	).Scan(&w.CreatedAt, &w.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrJobNotFound
		}
		return fmt.Errorf("inserting win: %w", err)
	}

	if err := r.replaceWinTags(ctx, tx, w.UserID, w.ID, tagIDs); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

func (r *Repository) Update(ctx context.Context, w *Win, tagIDs []uuid.UUID) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("beginning transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	result, err := tx.Exec(ctx,
		`UPDATE wins SET title = $3, description = $4, occurred_on = $5, category = $6,
			job_id = $7, saving_minor = $8, saving_currency = $9, saving_period = $10,
			updated_at = NOW()
		WHERE id = $1 AND user_id = $2
			AND ($7::uuid IS NULL OR EXISTS (SELECT 1 FROM jobs WHERE id = $7 AND user_id = $2))`,
		w.ID, w.UserID, w.Title, w.Description, w.OccurredOn, w.Category,
		w.JobID, w.SavingMinor, w.SavingCurrency, w.SavingPeriod,
	)
	if err != nil {
		return fmt.Errorf("updating win: %w", err)
	}
	if result.RowsAffected() == 0 {
		// Callers load the win first, so with a role set the guard is the
		// likely reason no row matched.
		if w.JobID != nil {
			return ErrJobNotFound
		}
		return fmt.Errorf("win not found")
	}

	if err := r.replaceWinTags(ctx, tx, w.UserID, w.ID, tagIDs); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

// roleCoverageCTE lists the user's unlinked wins with how many of the user's
// roles cover the win's date, and the role when there is exactly one. Open
// ended roles (no end date) cover every later date.
const roleCoverageCTE = `coverage AS (
	SELECT w.id, COUNT(*) AS roles, (array_agg(j.id))[1] AS job_id
	FROM wins w
	JOIN jobs j ON j.user_id = w.user_id
		AND j.start_date <= w.occurred_on
		AND (j.end_date IS NULL OR j.end_date >= w.occurred_on)
	WHERE w.user_id = $1 AND w.job_id IS NULL
	GROUP BY w.id
)`

const previewRoleBackfillSQL = `WITH ` + roleCoverageCTE + `
	SELECT COUNT(*) FILTER (WHERE roles = 1), COUNT(*) FILTER (WHERE roles > 1)
	FROM coverage`

// linkRolesSQL links and counts in one statement. The UPDATE repeats the
// unlinked and date coverage checks against the row it writes, because
// Postgres re-evaluates them on a row changed concurrently: a link made
// meanwhile is never overwritten, and a win whose date moved out of the role
// is left alone.
const linkRolesSQL = `WITH ` + roleCoverageCTE + `,
	linked AS (
		UPDATE wins w SET job_id = c.job_id, updated_at = NOW()
		FROM coverage c
		JOIN jobs j ON j.id = c.job_id AND j.user_id = $1
		WHERE c.roles = 1 AND w.id = c.id AND w.user_id = $1 AND w.job_id IS NULL
			AND j.start_date <= w.occurred_on
			AND (j.end_date IS NULL OR j.end_date >= w.occurred_on)
		RETURNING w.id
	)
	SELECT (SELECT COUNT(*) FROM linked), (SELECT COUNT(*) FROM coverage WHERE roles > 1)`

func (r *Repository) PreviewRoleBackfill(ctx context.Context, userID uuid.UUID) (RoleBackfillPreview, error) {
	var out RoleBackfillPreview
	if err := r.pool.QueryRow(ctx, previewRoleBackfillSQL, userID).Scan(&out.Linkable, &out.Ambiguous); err != nil {
		return RoleBackfillPreview{}, fmt.Errorf("previewing role backfill: %w", err)
	}
	return out, nil
}

func (r *Repository) LinkRoles(ctx context.Context, userID uuid.UUID) (RoleBackfillResult, error) {
	var out RoleBackfillResult
	if err := r.pool.QueryRow(ctx, linkRolesSQL, userID).Scan(&out.Linked, &out.Ambiguous); err != nil {
		// A role deleted while the statement ran fails the job_id foreign key.
		// The statement is atomic, so nothing was linked and a retry is safe.
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" && pgErr.ConstraintName == "wins_job_id_fkey" {
			return RoleBackfillResult{}, ErrRolesChanged
		}
		return RoleBackfillResult{}, fmt.Errorf("linking wins to roles: %w", err)
	}
	return out, nil
}

func (r *Repository) Delete(ctx context.Context, userID, winID uuid.UUID) error {
	result, err := r.pool.Exec(ctx,
		`DELETE FROM wins WHERE id = $1 AND user_id = $2`,
		winID, userID,
	)
	if err != nil {
		return fmt.Errorf("deleting win: %w", err)
	}
	if result.RowsAffected() == 0 {
		return fmt.Errorf("win not found")
	}
	return nil
}

// replaceWinTags deletes existing win_tags for the win, then inserts the new set.
// Only tags owned by the same user are attached; the foreign key alone would let
// a client link, and then read, another user's tag by guessing its ID. Selecting
// from tags also collapses duplicate IDs in the request.
func (r *Repository) replaceWinTags(ctx context.Context, tx pgx.Tx, userID, winID uuid.UUID, tagIDs []uuid.UUID) error {
	if _, err := tx.Exec(ctx, `DELETE FROM win_tags WHERE win_id = $1`, winID); err != nil {
		return fmt.Errorf("clearing win tags: %w", err)
	}
	if len(tagIDs) == 0 {
		return nil
	}

	if _, err := tx.Exec(ctx,
		`INSERT INTO win_tags (win_id, tag_id)
		SELECT $1, t.id FROM tags t WHERE t.id = ANY($2) AND t.user_id = $3`,
		winID, tagIDs, userID,
	); err != nil {
		return fmt.Errorf("inserting win tags: %w", err)
	}

	return nil
}

// loadTagsForWins loads tags for a slice of wins in a single query and assigns them in place.
func (r *Repository) loadTagsForWins(ctx context.Context, wins []Win, winIDs []uuid.UUID) error {
	rows, err := r.pool.Query(ctx,
		`SELECT wt.win_id, t.id, t.user_id, t.name, t.colour
		FROM win_tags wt
		JOIN wins w ON w.id = wt.win_id
		JOIN tags t ON t.id = wt.tag_id AND t.user_id = w.user_id
		WHERE wt.win_id = ANY($1)
		ORDER BY t.name`,
		winIDs,
	)
	if err != nil {
		return fmt.Errorf("loading win tags: %w", err)
	}
	defer rows.Close()

	tagMap := make(map[uuid.UUID][]tag.Tag)
	for rows.Next() {
		var winID uuid.UUID
		var t tag.Tag
		if err := rows.Scan(&winID, &t.ID, &t.UserID, &t.Name, &t.Colour); err != nil {
			return fmt.Errorf("scanning win tag: %w", err)
		}
		tagMap[winID] = append(tagMap[winID], t)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterating win tags: %w", err)
	}

	for i := range wins {
		if tags, ok := tagMap[wins[i].ID]; ok {
			wins[i].Tags = tags
		}
	}

	return nil
}

// getTagsForWin loads tags for a single win.
func (r *Repository) getTagsForWin(ctx context.Context, winID uuid.UUID) ([]tag.Tag, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT t.id, t.user_id, t.name, t.colour
		FROM win_tags wt
		JOIN wins w ON w.id = wt.win_id
		JOIN tags t ON t.id = wt.tag_id AND t.user_id = w.user_id
		WHERE wt.win_id = $1
		ORDER BY t.name`,
		winID,
	)
	if err != nil {
		return nil, fmt.Errorf("loading tags for win: %w", err)
	}
	defer rows.Close()

	var tags []tag.Tag
	for rows.Next() {
		var t tag.Tag
		if err := rows.Scan(&t.ID, &t.UserID, &t.Name, &t.Colour); err != nil {
			return nil, fmt.Errorf("scanning tag: %w", err)
		}
		tags = append(tags, t)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if tags == nil {
		tags = []tag.Tag{}
	}
	return tags, nil
}
