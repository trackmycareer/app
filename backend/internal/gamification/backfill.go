package gamification

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"
)

const (
	streakBackfillBatchSize = 500
	streakBackfillTimeout   = 10 * time.Second
)

// StartStreakBackfill converts every streak row written under the old rules
// in a background goroutine, so dormant users are converted as well as those
// who come back. It returns immediately and stops when ctx is cancelled. Rows
// are visited once each in user_id order, so a row that fails is logged and
// left for the lazy recompute rather than retried in a loop.
func (s *Service) StartStreakBackfill(ctx context.Context) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				slog.Error("streak backfill stopped unexpectedly", "panic", r)
			}
		}()
		s.runStreakBackfill(ctx)
	}()
}

func (s *Service) runStreakBackfill(ctx context.Context) {
	start := s.now()
	slog.Info("streak backfill started")

	var converted, failed int
	cursor := uuid.Nil
	for {
		if ctx.Err() != nil {
			slog.Info("streak backfill cancelled", "converted", converted, "failed", failed)
			return
		}

		ids, err := s.listLegacyBatch(ctx, cursor)
		if err != nil {
			if ctx.Err() != nil {
				slog.Info("streak backfill cancelled", "converted", converted, "failed", failed)
				return
			}
			slog.Error("streak backfill could not list rows", "error", err.Error(), "converted", converted, "failed", failed)
			return
		}
		if len(ids) == 0 {
			break
		}

		for _, id := range ids {
			if ctx.Err() != nil {
				break
			}
			if err := s.convertLegacyStreak(ctx, id); err != nil {
				failed++
				slog.Warn("streak backfill failed for user", "error", err.Error(), "user_id", id.String())
				continue
			}
			converted++
		}
		cursor = ids[len(ids)-1]

		if len(ids) < streakBackfillBatchSize {
			break
		}
	}

	slog.Info("streak backfill finished",
		"converted", converted,
		"failed", failed,
		"duration_ms", s.now().Sub(start).Milliseconds(),
	)
}

func (s *Service) listLegacyBatch(ctx context.Context, after uuid.UUID) ([]uuid.UUID, error) {
	ctx, cancel := context.WithTimeout(ctx, streakBackfillTimeout)
	defer cancel()
	return s.repo.ListLegacyStreakUserIDs(ctx, streakRulesVersion, after, streakBackfillBatchSize)
}

func (s *Service) convertLegacyStreak(ctx context.Context, userID uuid.UUID) error {
	ctx, cancel := context.WithTimeout(ctx, streakBackfillTimeout)
	defer cancel()

	loc, err := s.userLocation(ctx, userID)
	if err != nil {
		return err
	}
	streak, err := s.repo.GetOrCreateStreak(ctx, userID)
	if err != nil {
		return err
	}
	_, err = s.ensureCurrentRules(ctx, streak, loc)
	return err
}
