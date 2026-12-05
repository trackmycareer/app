// Package scheduler runs background jobs on a fixed daily hour or a fixed
// interval inside the API process. Jobs must be idempotent: every caller
// guards its side effects with a database claim or dedup key, so overlapping
// runs on two instances are safe.
package scheduler

import (
	"context"
	"log/slog"
	"runtime/debug"
	"time"
)

// startupDelay lets the HTTP server settle before the first catch-up run.
const startupDelay = 10 * time.Second

// Daily runs fn once shortly after startup (so a job is not silent until its
// first scheduled hour) and then every day at hourUTC. It returns immediately
// and stops when ctx is cancelled. UTC is used so the schedule never shifts
// across daylight saving transitions.
func Daily(ctx context.Context, name string, hourUTC int, fn func(context.Context)) {
	go func() {
		if !sleep(ctx, startupDelay) {
			return
		}
		run(ctx, name, fn)
		for {
			if !sleep(ctx, time.Until(nextRunAt(time.Now().UTC(), hourUTC))) {
				return
			}
			run(ctx, name, fn)
		}
	}()
}

// Every runs fn on ticks aligned to interval (for 15 minutes: :00, :15, :30,
// :45), starting with the first aligned tick after startupDelay. It returns
// immediately and stops when ctx is cancelled.
func Every(ctx context.Context, name string, interval time.Duration, fn func(context.Context)) {
	go func() {
		if !sleep(ctx, startupDelay) {
			return
		}
		for {
			if !sleep(ctx, time.Until(nextTick(time.Now().UTC(), interval))) {
				return
			}
			run(ctx, name, fn)
		}
	}()
}

// sleep waits for d or until ctx is done, reporting whether to carry on.
func sleep(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

// run calls fn with panic recovery, so one bad run cannot kill the loop or
// the process, and records its start and finish.
func run(ctx context.Context, name string, fn func(context.Context)) {
	start := time.Now()
	slog.Info("scheduled job started", "job", name)
	defer func() {
		if r := recover(); r != nil {
			slog.Error("scheduled job panicked", "job", name, "panic", r, "stack", string(debug.Stack()))
			return
		}
		slog.Info("scheduled job finished", "job", name, "duration_ms", time.Since(start).Milliseconds())
	}()
	fn(ctx)
}

// nextRunAt returns the next instant at the given hour (in now's location)
// strictly after now. Recomputing this each iteration avoids the cumulative
// drift a fixed 24h ticker would suffer if a run is slow or the process pauses.
func nextRunAt(now time.Time, hour int) time.Time {
	next := time.Date(now.Year(), now.Month(), now.Day(), hour, 0, 0, 0, now.Location())
	if !next.After(now) {
		next = next.Add(24 * time.Hour)
	}
	return next
}

// nextTick returns the next multiple of interval (since the Unix epoch)
// strictly after now.
func nextTick(now time.Time, interval time.Duration) time.Time {
	return now.Truncate(interval).Add(interval)
}
