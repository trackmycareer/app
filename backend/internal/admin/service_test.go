package admin

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/trackmycareer/app/internal/gamification"
	"github.com/trackmycareer/app/pkg/types"
)

type fakeStreaks struct {
	streak *gamification.UserStreak
	err    error
	calls  int
}

func (f *fakeStreaks) GetStreak(context.Context, uuid.UUID) (*gamification.UserStreak, error) {
	f.calls++
	return f.streak, f.err
}

func TestApplyEffectiveStreak(t *testing.T) {
	lastStored := mustDate(t, "2026-11-20")
	lastLive := mustDate(t, "2026-11-21")
	stored := GamificationSummary{CurrentStreak: 9, LongestStreak: 12, LastActiveOn: &lastStored}

	tests := []struct {
		name      string
		hasStreak bool
		fake      *fakeStreaks
		wantCalls int
		wantErr   bool
		want      GamificationSummary
	}{
		{
			name:      "lapsed streak reads as the service reports it",
			hasStreak: true,
			fake:      &fakeStreaks{streak: &gamification.UserStreak{CurrentStreak: 0, LongestStreak: 12, LastActiveOn: &lastLive}},
			wantCalls: 1,
			want:      GamificationSummary{CurrentStreak: 0, LongestStreak: 12, LastActiveOn: &lastLive},
		},
		{
			name:      "no streak row never calls the service, so no row is created",
			hasStreak: false,
			fake:      &fakeStreaks{streak: &gamification.UserStreak{CurrentStreak: 3}},
			wantCalls: 0,
			want:      stored,
		},
		{
			name:      "service error is returned",
			hasStreak: true,
			fake:      &fakeStreaks{err: errors.New("db down")},
			wantCalls: 1,
			wantErr:   true,
			want:      stored,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := &Service{streaks: tt.fake}
			got := stored
			err := s.applyEffectiveStreak(context.Background(), uuid.New(), tt.hasStreak, &got)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.fake.calls != tt.wantCalls {
				t.Errorf("calls = %d, want %d", tt.fake.calls, tt.wantCalls)
			}
			if got.CurrentStreak != tt.want.CurrentStreak || got.LongestStreak != tt.want.LongestStreak ||
				got.LastActiveOn.String() != tt.want.LastActiveOn.String() {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestApplyEffectiveStreakWithoutReader(t *testing.T) {
	s := &Service{}
	g := GamificationSummary{CurrentStreak: 4}
	if err := s.applyEffectiveStreak(context.Background(), uuid.New(), true, &g); err != nil || g.CurrentStreak != 4 {
		t.Fatalf("err = %v, streak = %d", err, g.CurrentStreak)
	}
}

func mustDate(t *testing.T, s string) types.Date {
	t.Helper()
	d, err := types.ParseDate(s)
	if err != nil {
		t.Fatalf("parsing %s: %v", s, err)
	}
	return d
}
