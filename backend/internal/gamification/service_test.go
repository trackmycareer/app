package gamification

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
)

func newTestService(t *testing.T, repo *fakeRepo, now string) *Service {
	t.Helper()
	svc := NewService(repo)
	at := instant(t, now)
	svc.now = func() time.Time { return at }
	return svc
}

func TestRecordActivityStreakActions(t *testing.T) {
	tests := []struct {
		name        string
		action      string
		wantCurrent int
		wantLast    string
	}{
		{"win_created advances the streak", "win_created", 4, "2026-12-04"},
		{"job_updated leaves the streak unchanged", "job_updated", 3, "2026-12-03"},
		{"compensation_updated leaves the streak unchanged", "compensation_updated", 3, "2026-12-03"},
		{"job_created leaves the streak unchanged", "job_created", 3, "2026-12-03"},
		{"unknown action leaves the streak unchanged", "something_else", 3, "2026-12-03"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := newFakeRepo()
			userID := uuid.New()
			repo.streaks[userID] = &UserStreak{
				UserID: userID, CurrentStreak: 3, LongestStreak: 5,
				LastActiveOn: datePtr(t, "2026-12-03"), RulesVersion: streakRulesVersion,
			}
			svc := newTestService(t, repo, "2026-12-04 09:00")

			if _, err := svc.RecordActivity(context.Background(), userID, tt.action, nil); err != nil {
				t.Fatalf("RecordActivity: %v", err)
			}

			st := repo.streaks[userID]
			if st.CurrentStreak != tt.wantCurrent || dateString(st.LastActiveOn) != tt.wantLast {
				t.Errorf("got (%d, %s), want (%d, %s)", st.CurrentStreak, dateString(st.LastActiveOn), tt.wantCurrent, tt.wantLast)
			}
			if len(repo.activity) != 1 || repo.activity[0] != tt.action {
				t.Errorf("activity log = %v, want [%s]", repo.activity, tt.action)
			}
		})
	}
}

func TestRecordActivityUsesUserZone(t *testing.T) {
	repo := newFakeRepo()
	userID := uuid.New()
	repo.timezones[userID] = "Pacific/Auckland"
	repo.streaks[userID] = &UserStreak{
		UserID: userID, CurrentStreak: 2, LongestStreak: 2,
		LastActiveOn: datePtr(t, "2026-12-04"), RulesVersion: streakRulesVersion,
	}
	// 12:00 UTC is 01:00 on 12-05 in Auckland.
	svc := newTestService(t, repo, "2026-12-04 12:00")

	if _, err := svc.RecordActivity(context.Background(), userID, "win_created", nil); err != nil {
		t.Fatalf("RecordActivity: %v", err)
	}
	st := repo.streaks[userID]
	if st.CurrentStreak != 3 || dateString(st.LastActiveOn) != "2026-12-05" {
		t.Errorf("got (%d, %s), want (3, 2026-12-05)", st.CurrentStreak, dateString(st.LastActiveOn))
	}
}

func TestRecordActivitySameDaySkipsWrite(t *testing.T) {
	repo := newFakeRepo()
	userID := uuid.New()
	repo.streaks[userID] = &UserStreak{
		UserID: userID, CurrentStreak: 2, LongestStreak: 2,
		LastActiveOn: datePtr(t, "2026-12-04"), RulesVersion: streakRulesVersion,
	}
	svc := newTestService(t, repo, "2026-12-04 18:00")

	if _, err := svc.RecordActivity(context.Background(), userID, "win_created", nil); err != nil {
		t.Fatalf("RecordActivity: %v", err)
	}
	if repo.writes != 0 {
		t.Errorf("writes = %d, want 0", repo.writes)
	}
}

func TestLegacyRowRecompute(t *testing.T) {
	tests := []struct {
		name       string
		run        func(ctx context.Context, svc *Service, userID uuid.UUID) error
		wantStored int
		wantLast   string
	}{
		{
			name: "RecordActivity",
			run: func(ctx context.Context, svc *Service, userID uuid.UUID) error {
				_, err := svc.RecordActivity(ctx, userID, "win_created", nil)
				return err
			},
			wantStored: 3, wantLast: "2026-12-04",
		},
		{
			name: "GetStreak",
			run: func(ctx context.Context, svc *Service, userID uuid.UUID) error {
				_, err := svc.GetStreak(ctx, userID)
				return err
			},
			wantStored: 3, wantLast: "2026-12-04",
		},
		{
			name: "GetProgress",
			run: func(ctx context.Context, svc *Service, userID uuid.UUID) error {
				_, err := svc.GetProgress(ctx, userID)
				return err
			},
			wantStored: 3, wantLast: "2026-12-04",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := newFakeRepo()
			userID := uuid.New()
			// Old rules counted job saves every day, giving a long streak and record.
			repo.streaks[userID] = &UserStreak{
				UserID: userID, CurrentStreak: 20, LongestStreak: 25,
				LastActiveOn: datePtr(t, "2026-12-04"), RulesVersion: 1,
			}
			// Wins on 12-01, 12-02 and 12-04 (12-03 frozen) give 3 under the new rules.
			repo.wins[userID] = []time.Time{
				instant(t, "2026-12-04 08:00"),
				instant(t, "2026-12-01 09:00"),
				instant(t, "2026-12-02 09:00"),
			}
			svc := newTestService(t, repo, "2026-12-04 09:00")

			if err := tt.run(context.Background(), svc, userID); err != nil {
				t.Fatalf("call: %v", err)
			}

			st := repo.streaks[userID]
			if st.RulesVersion != streakRulesVersion {
				t.Errorf("rules version = %d, want %d", st.RulesVersion, streakRulesVersion)
			}
			if st.CurrentStreak != tt.wantStored {
				t.Errorf("current = %d, want %d", st.CurrentStreak, tt.wantStored)
			}
			if st.LongestStreak != 25 {
				t.Errorf("longest = %d, want 25 (max of stored and replayed)", st.LongestStreak)
			}
			if dateString(st.LastActiveOn) != tt.wantLast {
				t.Errorf("last active = %s, want %s", dateString(st.LastActiveOn), tt.wantLast)
			}
			if dateString(st.FreezeUsedAt) != "2026-12-03" {
				t.Errorf("freeze used = %s, want 2026-12-03", dateString(st.FreezeUsedAt))
			}
		})
	}
}

func TestLegacyRowRecomputedOnlyOnce(t *testing.T) {
	repo := newFakeRepo()
	userID := uuid.New()
	repo.streaks[userID] = &UserStreak{UserID: userID, CurrentStreak: 4, LongestStreak: 4, RulesVersion: 1}
	svc := newTestService(t, repo, "2026-12-04 09:00")

	ctx := context.Background()
	for range 3 {
		if _, err := svc.GetStreak(ctx, userID); err != nil {
			t.Fatalf("GetStreak: %v", err)
		}
	}
	if repo.writes != 1 {
		t.Errorf("writes = %d, want 1", repo.writes)
	}
}

func TestGetStreakEffectiveValue(t *testing.T) {
	tests := []struct {
		name        string
		now         string
		zone        string
		last        string
		freezeUsed  string
		wantCurrent int
		wantFreeze  bool
	}{
		{"active today", "2026-12-04 09:00", "", "2026-12-04", "", 7, true},
		{"stale for weeks reads 0", "2026-12-04 09:00", "", "2026-11-01", "", 0, true},
		{"one missed day pending a freeze", "2026-12-04 09:00", "", "2026-12-02", "", 7, false},
		{"freeze already spent this week", "2026-12-04 09:00", "", "2026-12-02", "2026-12-01", 0, false},
		// In UTC today would be 12-05 and the missed 12-04 could not be frozen.
		{"local today decides, not UTC", "2026-12-05 03:00", "America/Los_Angeles", "2026-12-03", "2026-12-01", 7, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := newFakeRepo()
			userID := uuid.New()
			if tt.zone != "" {
				repo.timezones[userID] = tt.zone
			}
			repo.streaks[userID] = &UserStreak{
				UserID: userID, CurrentStreak: 7, LongestStreak: 9,
				LastActiveOn: datePtr(t, tt.last), FreezeUsedAt: datePtr(t, tt.freezeUsed),
				RulesVersion: streakRulesVersion,
			}
			svc := newTestService(t, repo, tt.now)
			ctx := context.Background()

			got, err := svc.GetStreak(ctx, userID)
			if err != nil {
				t.Fatalf("GetStreak: %v", err)
			}
			if got.CurrentStreak != tt.wantCurrent {
				t.Errorf("current = %d, want %d", got.CurrentStreak, tt.wantCurrent)
			}
			if got.LongestStreak != 9 {
				t.Errorf("longest = %d, want 9", got.LongestStreak)
			}
			if got.FreezeAvailableThisWeek != tt.wantFreeze {
				t.Errorf("freeze available = %v, want %v", got.FreezeAvailableThisWeek, tt.wantFreeze)
			}

			progress, err := svc.GetProgress(ctx, userID)
			if err != nil {
				t.Fatalf("GetProgress: %v", err)
			}
			if progress.CurrentStreak != tt.wantCurrent {
				t.Errorf("progress current = %d, want %d", progress.CurrentStreak, tt.wantCurrent)
			}

			if repo.writes != 0 {
				t.Errorf("reads wrote %d times, want 0", repo.writes)
			}
			if repo.streaks[userID].CurrentStreak != 7 {
				t.Errorf("stored current changed to %d", repo.streaks[userID].CurrentStreak)
			}
		})
	}
}

func TestUserStreakJSON(t *testing.T) {
	st := UserStreak{CurrentStreak: 2, FreezeAvailableThisWeek: true, RulesVersion: 2}
	b, err := json.Marshal(st)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if m["freeze_available_this_week"] != true {
		t.Errorf("freeze_available_this_week = %v, want true", m["freeze_available_this_week"])
	}
	if _, ok := m["rules_version"]; ok {
		t.Error("rules_version must not be exposed")
	}
	if _, ok := m["RulesVersion"]; ok {
		t.Error("RulesVersion must not be exposed")
	}
}

func TestStreakBackfill(t *testing.T) {
	tests := []struct {
		name   string
		legacy int
		cancel bool
	}{
		{"no legacy rows", 0, false},
		{"fewer than a batch", 3, false},
		{"exactly one batch", streakBackfillBatchSize, false},
		{"more than one batch", streakBackfillBatchSize + 7, false},
		{"cancelled before start", 5, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := newFakeRepo()
			for range tt.legacy {
				id := uuid.New()
				repo.streaks[id] = &UserStreak{UserID: id, CurrentStreak: 2, LongestStreak: 6, RulesVersion: 1}
			}
			current := uuid.New()
			repo.streaks[current] = &UserStreak{UserID: current, CurrentStreak: 1, LongestStreak: 1, RulesVersion: streakRulesVersion}
			svc := newTestService(t, repo, "2026-12-04 09:00")

			ctx, cancel := context.WithCancel(context.Background())
			if tt.cancel {
				cancel()
			} else {
				defer cancel()
			}
			svc.runStreakBackfill(ctx)

			var remaining int
			for id, st := range repo.streaks {
				if st.RulesVersion < streakRulesVersion {
					remaining++
					continue
				}
				if id != current && st.LongestStreak != 6 {
					t.Errorf("longest = %d, want 6 kept", st.LongestStreak)
				}
			}
			want := 0
			if tt.cancel {
				want = tt.legacy
			}
			if remaining != want {
				t.Errorf("legacy rows left = %d, want %d", remaining, want)
			}
			if repo.streaks[current].CurrentStreak != 1 {
				t.Error("current-rules row was rewritten")
			}
		})
	}
}

func TestStartStreakBackfillReturnsImmediately(t *testing.T) {
	repo := newFakeRepo()
	id := uuid.New()
	repo.streaks[id] = &UserStreak{UserID: id, RulesVersion: 1}
	svc := newTestService(t, repo, "2026-12-04 09:00")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Holding the lock blocks the goroutine; the call must still return.
	repo.mu.Lock()
	svc.StartStreakBackfill(ctx)
	repo.mu.Unlock()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		repo.mu.Lock()
		v := repo.streaks[id].RulesVersion
		repo.mu.Unlock()
		if v == streakRulesVersion {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Error("backfill did not convert the legacy row")
}
