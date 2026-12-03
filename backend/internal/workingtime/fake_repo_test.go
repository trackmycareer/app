package workingtime

import (
	"context"

	"github.com/google/uuid"
)

// fakeRepo is an in-memory stand-in for the pgx repository. Like the real table
// it stores hours as tenths, so tests exercise the same conversion.
type fakeRepo struct {
	rows      map[uuid.UUID]storedRow
	getErr    error
	upsertErr error
	upserts   int
}

type storedRow struct {
	days, tenths, weeks int
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{rows: make(map[uuid.UUID]storedRow)}
}

func (f *fakeRepo) Get(_ context.Context, userID uuid.UUID) (WorkingTime, error) {
	if f.getErr != nil {
		return WorkingTime{}, f.getErr
	}
	row, ok := f.rows[userID]
	if !ok {
		return WorkingTime{}, ErrNotFound
	}
	return WorkingTime{DaysPerYear: row.days, HoursPerYear: tenthsToHours(row.tenths), WeeksPerYear: row.weeks}, nil
}

func (f *fakeRepo) Upsert(_ context.Context, userID uuid.UUID, wt WorkingTime) (WorkingTime, error) {
	f.upserts++
	if f.upsertErr != nil {
		return WorkingTime{}, f.upsertErr
	}
	row := storedRow{days: wt.DaysPerYear, tenths: hoursToTenths(wt.HoursPerYear), weeks: wt.WeeksPerYear}
	f.rows[userID] = row
	return WorkingTime{DaysPerYear: row.days, HoursPerYear: tenthsToHours(row.tenths), WeeksPerYear: row.weeks}, nil
}
