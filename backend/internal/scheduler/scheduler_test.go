package scheduler

import (
	"context"
	"testing"
	"time"
)

func TestNextRunAt(t *testing.T) {
	const hour = 8

	tests := []struct {
		name string
		now  time.Time
		want time.Time
	}{
		{
			name: "before target hour same day",
			now:  time.Date(2026, 6, 27, 6, 0, 0, 0, time.UTC),
			want: time.Date(2026, 6, 27, 8, 0, 0, 0, time.UTC),
		},
		{
			name: "exactly target hour rolls to next day",
			now:  time.Date(2026, 6, 27, 8, 0, 0, 0, time.UTC),
			want: time.Date(2026, 6, 28, 8, 0, 0, 0, time.UTC),
		},
		{
			name: "after target hour rolls to next day",
			now:  time.Date(2026, 6, 27, 9, 30, 0, 0, time.UTC),
			want: time.Date(2026, 6, 28, 8, 0, 0, 0, time.UTC),
		},
		{
			name: "one second before target hour",
			now:  time.Date(2026, 6, 27, 7, 59, 59, 0, time.UTC),
			want: time.Date(2026, 6, 27, 8, 0, 0, 0, time.UTC),
		},
		{
			name: "month boundary",
			now:  time.Date(2026, 6, 30, 23, 30, 0, 0, time.UTC),
			want: time.Date(2026, 7, 1, 8, 0, 0, 0, time.UTC),
		},
		{
			name: "year boundary",
			now:  time.Date(2026, 12, 31, 23, 30, 0, 0, time.UTC),
			want: time.Date(2027, 1, 1, 8, 0, 0, 0, time.UTC),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := nextRunAt(tt.now, hour)
			if !got.Equal(tt.want) {
				t.Errorf("nextRunAt(%v) = %v, want %v", tt.now, got, tt.want)
			}
			if !got.After(tt.now) {
				t.Errorf("nextRunAt(%v) = %v is not strictly after now", tt.now, got)
			}
		})
	}
}

func TestNextTick(t *testing.T) {
	const quarter = 15 * time.Minute

	tests := []struct {
		name string
		now  time.Time
		want time.Time
	}{
		{"mid quarter", time.Date(2026, 12, 4, 14, 7, 30, 0, time.UTC), time.Date(2026, 12, 4, 14, 15, 0, 0, time.UTC)},
		{"exactly on a tick moves to the next", time.Date(2026, 12, 4, 14, 15, 0, 0, time.UTC), time.Date(2026, 12, 4, 14, 30, 0, 0, time.UTC)},
		{"one nanosecond before a tick", time.Date(2026, 12, 4, 14, 29, 59, 999999999, time.UTC), time.Date(2026, 12, 4, 14, 30, 0, 0, time.UTC)},
		{"hour boundary", time.Date(2026, 12, 4, 14, 50, 0, 0, time.UTC), time.Date(2026, 12, 4, 15, 0, 0, 0, time.UTC)},
		{"day boundary", time.Date(2026, 12, 31, 23, 59, 0, 0, time.UTC), time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := nextTick(tt.now, quarter)
			if !got.Equal(tt.want) {
				t.Errorf("nextTick(%v) = %v, want %v", tt.now, got, tt.want)
			}
			if !got.After(tt.now) {
				t.Errorf("nextTick(%v) = %v is not strictly after now", tt.now, got)
			}
		})
	}
}

func TestRunRecoversFromPanic(t *testing.T) {
	ran := false
	run(context.Background(), "test", func(context.Context) {
		ran = true
		panic("boom")
	})
	if !ran {
		t.Fatal("fn did not run")
	}
}

func TestSleepStopsOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if sleep(ctx, time.Hour) {
		t.Fatal("sleep should report false once the context is cancelled")
	}
}
