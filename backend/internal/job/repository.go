package job

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrNotFound is returned for a job that is missing or owned by another user.
var ErrNotFound = errors.New("job not found")

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

const jobColumns = `id, user_id, company, title, start_date, end_date, employment_type,
	transition_type, location, work_mode, responsibilities, notes, sort_order,
	review_reminders, review_months, review_next_date,
	review_discovery_dismissed_at IS NOT NULL,
	created_at, updated_at`

func scanJob(row pgx.Row) (Job, error) {
	var (
		j      Job
		months []int16
	)
	err := row.Scan(
		&j.ID, &j.UserID, &j.Company, &j.Title, &j.StartDate, &j.EndDate,
		&j.EmploymentType, &j.TransitionType, &j.Location, &j.WorkMode,
		&j.Responsibilities, &j.Notes, &j.SortOrder,
		&j.Review.Reminders, &months, &j.Review.NextDate,
		&j.ReviewDiscoveryDismissed,
		&j.CreatedAt, &j.UpdatedAt,
	)
	if err != nil {
		return Job{}, err
	}
	j.Review.Months = monthsFromDB(months)
	return j, nil
}

func monthsFromDB(in []int16) []int {
	out := make([]int, len(in))
	for i, m := range in {
		out[i] = int(m)
	}
	return out
}

// monthsToDB never returns nil: a nil slice would be written as NULL and
// break the column's NOT NULL constraint.
func monthsToDB(in []int) []int16 {
	out := make([]int16, len(in))
	for i, m := range in {
		out[i] = int16(m)
	}
	return out
}

func (r *Repository) List(ctx context.Context, userID uuid.UUID) ([]Job, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT `+jobColumns+`
		FROM jobs
		WHERE user_id = $1
		ORDER BY start_date DESC, created_at DESC`,
		userID,
	)
	if err != nil {
		return nil, fmt.Errorf("listing jobs: %w", err)
	}
	defer rows.Close()

	var jobs []Job
	for rows.Next() {
		j, err := scanJob(rows)
		if err != nil {
			return nil, fmt.Errorf("scanning job: %w", err)
		}
		jobs = append(jobs, j)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating jobs: %w", err)
	}

	return jobs, nil
}

func (r *Repository) GetByID(ctx context.Context, userID, jobID uuid.UUID) (Job, error) {
	j, err := scanJob(r.pool.QueryRow(ctx,
		`SELECT `+jobColumns+`
		FROM jobs
		WHERE id = $1 AND user_id = $2`,
		jobID, userID,
	))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Job{}, ErrNotFound
		}
		return Job{}, fmt.Errorf("querying job: %w", err)
	}

	return j, nil
}

func (r *Repository) Create(ctx context.Context, j *Job) error {
	err := r.pool.QueryRow(ctx,
		`INSERT INTO jobs (id, user_id, company, title, start_date, end_date, employment_type,
			transition_type, location, work_mode, responsibilities, notes, sort_order,
			review_reminders, review_months, review_next_date)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)
		RETURNING created_at, updated_at`,
		j.ID, j.UserID, j.Company, j.Title, j.StartDate, j.EndDate, j.EmploymentType,
		j.TransitionType, j.Location, j.WorkMode, j.Responsibilities, j.Notes, j.SortOrder,
		j.Review.Reminders, monthsToDB(j.Review.Months), j.Review.NextDate,
	).Scan(&j.CreatedAt, &j.UpdatedAt)
	if err != nil {
		return fmt.Errorf("inserting job: %w", err)
	}

	return nil
}

func (r *Repository) Update(ctx context.Context, j *Job) error {
	result, err := r.pool.Exec(ctx,
		`UPDATE jobs SET company = $3, title = $4, start_date = $5, end_date = $6,
			employment_type = $7, transition_type = $8, location = $9, work_mode = $10,
			responsibilities = $11, notes = $12, sort_order = $13,
			review_reminders = $14, review_months = $15, review_next_date = $16,
			updated_at = NOW()
		WHERE id = $1 AND user_id = $2`,
		j.ID, j.UserID, j.Company, j.Title, j.StartDate, j.EndDate, j.EmploymentType,
		j.TransitionType, j.Location, j.WorkMode, j.Responsibilities, j.Notes, j.SortOrder,
		j.Review.Reminders, monthsToDB(j.Review.Months), j.Review.NextDate,
	)
	if err != nil {
		return fmt.Errorf("updating job: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrNotFound
	}

	return nil
}

// DismissReviewDiscovery records "Not now" on the prompt to set review months
// for a role.
func (r *Repository) DismissReviewDiscovery(ctx context.Context, userID, jobID uuid.UUID) error {
	result, err := r.pool.Exec(ctx,
		`UPDATE jobs SET review_discovery_dismissed_at = COALESCE(review_discovery_dismissed_at, NOW())
		WHERE id = $1 AND user_id = $2`,
		jobID, userID,
	)
	if err != nil {
		return fmt.Errorf("dismissing review discovery: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *Repository) Delete(ctx context.Context, userID, jobID uuid.UUID) error {
	result, err := r.pool.Exec(ctx,
		`DELETE FROM jobs WHERE id = $1 AND user_id = $2`,
		jobID, userID,
	)
	if err != nil {
		return fmt.Errorf("deleting job: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
