package workingtime

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrNotFound means the user has never saved a working time.
var ErrNotFound = errors.New("working time not found")

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) Get(ctx context.Context, userID uuid.UUID) (WorkingTime, error) {
	var (
		wt     WorkingTime
		tenths int
	)
	err := r.pool.QueryRow(ctx,
		`SELECT days_per_year, hours_per_year_tenths, weeks_per_year
		FROM working_time
		WHERE user_id = $1`,
		userID,
	).Scan(&wt.DaysPerYear, &tenths, &wt.WeeksPerYear)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return WorkingTime{}, ErrNotFound
		}
		return WorkingTime{}, fmt.Errorf("querying working time: %w", err)
	}
	wt.HoursPerYear = tenthsToHours(tenths)
	return wt, nil
}

// Upsert replaces the user's working time, creating the row on first save, and
// returns what was stored.
func (r *Repository) Upsert(ctx context.Context, userID uuid.UUID, wt WorkingTime) (WorkingTime, error) {
	var (
		saved  WorkingTime
		tenths int
	)
	err := r.pool.QueryRow(ctx,
		`INSERT INTO working_time (user_id, days_per_year, hours_per_year_tenths, weeks_per_year)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (user_id) DO UPDATE
		SET days_per_year = EXCLUDED.days_per_year,
			hours_per_year_tenths = EXCLUDED.hours_per_year_tenths,
			weeks_per_year = EXCLUDED.weeks_per_year,
			updated_at = NOW()
		RETURNING days_per_year, hours_per_year_tenths, weeks_per_year`,
		userID, wt.DaysPerYear, hoursToTenths(wt.HoursPerYear), wt.WeeksPerYear,
	).Scan(&saved.DaysPerYear, &tenths, &saved.WeeksPerYear)
	if err != nil {
		return WorkingTime{}, fmt.Errorf("saving working time: %w", err)
	}
	saved.HoursPerYear = tenthsToHours(tenths)
	return saved, nil
}
