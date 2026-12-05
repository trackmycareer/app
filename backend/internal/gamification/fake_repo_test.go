package gamification

import (
	"context"
	"sort"
	"sync"
	"time"

	"github.com/google/uuid"
)

// fakeRepo is an in-memory stand-in for the pgx repository, following the
// hand-written fake pattern used in the packet package. Only the streak,
// points and activity methods hold state; badge methods report no badges.
type fakeRepo struct {
	mu        sync.Mutex
	streaks   map[uuid.UUID]*UserStreak
	points    map[uuid.UUID]*UserPoints
	timezones map[uuid.UUID]string
	wins      map[uuid.UUID][]time.Time
	activity  []string
	locks     int
	writes    int
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{
		streaks:   map[uuid.UUID]*UserStreak{},
		points:    map[uuid.UUID]*UserPoints{},
		timezones: map[uuid.UUID]string{},
		wins:      map[uuid.UUID][]time.Time{},
	}
}

func (f *fakeRepo) streakRow(userID uuid.UUID) *UserStreak {
	st, ok := f.streaks[userID]
	if !ok {
		st = &UserStreak{UserID: userID, RulesVersion: streakRulesVersion}
		f.streaks[userID] = st
	}
	return st
}

func (f *fakeRepo) GetOrCreatePoints(_ context.Context, userID uuid.UUID) (*UserPoints, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p, ok := f.points[userID]
	if !ok {
		p = &UserPoints{UserID: userID, Level: 1}
		f.points[userID] = p
	}
	cp := *p
	return &cp, nil
}

func (f *fakeRepo) AddPoints(ctx context.Context, userID uuid.UUID, points int) (*UserPoints, error) {
	if _, err := f.GetOrCreatePoints(ctx, userID); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	p := f.points[userID]
	p.TotalPoints += points
	p.Level, _ = LevelForPoints(p.TotalPoints)
	cp := *p
	return &cp, nil
}

func (f *fakeRepo) GetOrCreateStreak(_ context.Context, userID uuid.UUID) (*UserStreak, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	cp := *f.streakRow(userID)
	return &cp, nil
}

func (f *fakeRepo) WithStreakLock(_ context.Context, userID uuid.UUID, fn func(st *UserStreak) (bool, error)) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.locks++
	cp := *f.streakRow(userID)
	write, err := fn(&cp)
	if err != nil {
		return err
	}
	if write {
		f.writes++
		f.streaks[userID] = &cp
	}
	return nil
}

func (f *fakeRepo) UserTimezone(_ context.Context, userID uuid.UUID) (*string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	tz, ok := f.timezones[userID]
	if !ok {
		return nil, nil
	}
	return &tz, nil
}

func (f *fakeRepo) WinCreatedTimes(_ context.Context, userID uuid.UUID) ([]time.Time, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := append([]time.Time{}, f.wins[userID]...)
	sort.Slice(out, func(i, j int) bool { return out[i].Before(out[j]) })
	return out, nil
}

func (f *fakeRepo) ListLegacyStreakUserIDs(_ context.Context, rulesVersion int, after uuid.UUID, limit int) ([]uuid.UUID, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var ids []uuid.UUID
	for id, st := range f.streaks {
		if st.RulesVersion < rulesVersion && id.String() > after.String() {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i].String() < ids[j].String() })
	if len(ids) > limit {
		ids = ids[:limit]
	}
	return ids, nil
}

func (f *fakeRepo) LogActivity(_ context.Context, _ uuid.UUID, action string, _ *uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.activity = append(f.activity, action)
	return nil
}

func (f *fakeRepo) HasRecentActivity(context.Context, uuid.UUID, string, *uuid.UUID, time.Time) (bool, error) {
	return false, nil
}

func (f *fakeRepo) GetHeatmap(context.Context, uuid.UUID, int) ([]HeatmapEntry, error) {
	return []HeatmapEntry{}, nil
}

func (f *fakeRepo) ListBadges(context.Context) ([]Badge, error) { return []Badge{}, nil }

func (f *fakeRepo) ListBadgesWithEarnedStatus(context.Context, uuid.UUID) ([]Badge, error) {
	return []Badge{}, nil
}

func (f *fakeRepo) AwardBadge(context.Context, uuid.UUID, uuid.UUID) error { return nil }

func (f *fakeRepo) CountUserBadges(context.Context, uuid.UUID) (int, error) { return 0, nil }

func (f *fakeRepo) GetEntityCount(context.Context, uuid.UUID, string) (int, error) { return 0, nil }

func (f *fakeRepo) ListAllUserIDs(context.Context) ([]uuid.UUID, error) { return nil, nil }

func (f *fakeRepo) GetBadgeByID(context.Context, uuid.UUID) (Badge, error) { return Badge{}, nil }

func (f *fakeRepo) CreateBadge(context.Context, *Badge) error { return nil }

func (f *fakeRepo) UpdateBadge(context.Context, *Badge) error { return nil }

func (f *fakeRepo) DeleteBadge(context.Context, uuid.UUID) error { return nil }
