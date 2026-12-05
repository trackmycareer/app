package gamification

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
)

// repo is the persistence surface the service and handler depend on. Every
// method that takes a userID scopes its query by it.
type repo interface {
	GetOrCreatePoints(ctx context.Context, userID uuid.UUID) (*UserPoints, error)
	AddPoints(ctx context.Context, userID uuid.UUID, points int) (*UserPoints, error)

	GetOrCreateStreak(ctx context.Context, userID uuid.UUID) (*UserStreak, error)
	WithStreakLock(ctx context.Context, userID uuid.UUID, fn func(st *UserStreak) (bool, error)) error
	UserTimezone(ctx context.Context, userID uuid.UUID) (*string, error)
	WinCreatedTimes(ctx context.Context, userID uuid.UUID) ([]time.Time, error)
	ListLegacyStreakUserIDs(ctx context.Context, rulesVersion int, after uuid.UUID, limit int) ([]uuid.UUID, error)

	LogActivity(ctx context.Context, userID uuid.UUID, action string, entityID *uuid.UUID) error
	HasRecentActivity(ctx context.Context, userID uuid.UUID, action string, entityID *uuid.UUID, since time.Time) (bool, error)
	GetHeatmap(ctx context.Context, userID uuid.UUID, days int) ([]HeatmapEntry, error)

	ListBadges(ctx context.Context) ([]Badge, error)
	ListBadgesWithEarnedStatus(ctx context.Context, userID uuid.UUID) ([]Badge, error)
	AwardBadge(ctx context.Context, userID, badgeID uuid.UUID) error
	CountUserBadges(ctx context.Context, userID uuid.UUID) (int, error)
	GetEntityCount(ctx context.Context, userID uuid.UUID, entity string) (int, error)
	ListAllUserIDs(ctx context.Context) ([]uuid.UUID, error)
	GetBadgeByID(ctx context.Context, badgeID uuid.UUID) (Badge, error)
	CreateBadge(ctx context.Context, b *Badge) error
	UpdateBadge(ctx context.Context, b *Badge) error
	DeleteBadge(ctx context.Context, badgeID uuid.UUID) error
}

// Service orchestrates gamification logic: points, streaks, badges, and activity logging.
type Service struct {
	repo repo
	now  func() time.Time
}

// NewService creates a new gamification service.
func NewService(r repo) *Service {
	return &Service{repo: r, now: time.Now}
}

// RecordActivity logs an action, awards points, updates the streak, and checks badge conditions.
// It returns any awards earned as a result (badges, level-ups).
func (s *Service) RecordActivity(ctx context.Context, userID uuid.UUID, action string, entityID *uuid.UUID) ([]Award, error) {
	var awards []Award

	// 1. Log the activity.
	if err := s.repo.LogActivity(ctx, userID, action, entityID); err != nil {
		return nil, fmt.Errorf("logging activity: %w", err)
	}

	// 2. Award points for the action, subject to a 24-hour cooldown per
	//    (user, action, entity) triple to prevent point farming.
	points := ActionPoints[action]
	if points > 0 {
		cooldownWindow := s.now().UTC().Add(-24 * time.Hour)
		recentlyAwarded, err := s.repo.HasRecentActivity(ctx, userID, action, entityID, cooldownWindow)
		if err != nil {
			return nil, fmt.Errorf("checking recent activity: %w", err)
		}

		if !recentlyAwarded {
			prevPoints, err := s.repo.GetOrCreatePoints(ctx, userID)
			if err != nil {
				return nil, fmt.Errorf("fetching points before add: %w", err)
			}
			prevLevel := prevPoints.Level

			userPoints, err := s.repo.AddPoints(ctx, userID, points)
			if err != nil {
				return nil, fmt.Errorf("adding points: %w", err)
			}

			// Check for level-up.
			newLevel, title := LevelForPoints(userPoints.TotalPoints)
			if newLevel > prevLevel {
				awards = append(awards, Award{
					Type:       "level_up",
					Level:      newLevel,
					LevelTitle: title,
				})
			}
		}
	}

	// 3. Update the streak. Only actions in streakActions count.
	if streakActions[action] {
		if err := s.updateStreak(ctx, userID, s.now()); err != nil {
			return nil, fmt.Errorf("updating streak: %w", err)
		}
	}

	// 4. Check badge conditions.
	badgeAwards, err := s.checkBadges(ctx, userID, action)
	if err != nil {
		return nil, fmt.Errorf("checking badges: %w", err)
	}
	awards = append(awards, badgeAwards...)

	// 5. Award bonus points for each badge earned.
	//    Badges cannot trigger further badges, so this is not recursive.
	badgeBonusPoints := ActionPoints["badge_earned"]
	for range badgeAwards {
		if badgeBonusPoints > 0 {
			if _, err := s.repo.AddPoints(ctx, userID, badgeBonusPoints); err != nil {
				return nil, fmt.Errorf("adding badge bonus points: %w", err)
			}
		}
	}

	return awards, nil
}

// RecalculationResult summarises the outcome of a bulk badge recalculation.
type RecalculationResult struct {
	UsersProcessed int `json:"users_processed"`
	BadgesAwarded  int `json:"badges_awarded"`
}

// RecalculateAllBadges re-evaluates badge conditions for every user and awards
// any badges whose conditions are now satisfied. Safe to call repeatedly because
// badge awards are idempotent.
func (s *Service) RecalculateAllBadges(ctx context.Context) (*RecalculationResult, error) {
	userIDs, err := s.repo.ListAllUserIDs(ctx)
	if err != nil {
		return nil, fmt.Errorf("listing users for recalculation: %w", err)
	}

	result := &RecalculationResult{UsersProcessed: len(userIDs)}
	for _, uid := range userIDs {
		awards, err := s.recalculateBadgesForUser(ctx, uid)
		if err != nil {
			slog.Warn("badge recalculation failed for user", "error", err.Error(), "user_id", uid.String())
			continue
		}
		result.BadgesAwarded += len(awards)
	}

	slog.Info("badge recalculation complete", "users_processed", result.UsersProcessed, "badges_awarded", result.BadgesAwarded)
	return result, nil
}

// GetProgress returns the aggregated gamification overview for a user.
func (s *Service) GetProgress(ctx context.Context, userID uuid.UUID) (*Progress, error) {
	points, err := s.repo.GetOrCreatePoints(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("fetching points: %w", err)
	}

	streak, err := s.GetStreak(ctx, userID)
	if err != nil {
		return nil, err
	}

	badgeCount, err := s.repo.CountUserBadges(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("counting badges: %w", err)
	}

	level, title := LevelForPoints(points.TotalPoints)
	nextLevel, nextLevelAt := NextLevelInfo(level)

	return &Progress{
		TotalPoints:   points.TotalPoints,
		Level:         level,
		LevelTitle:    title,
		NextLevel:     nextLevel,
		NextLevelAt:   nextLevelAt,
		BadgesEarned:  badgeCount,
		CurrentStreak: streak.CurrentStreak,
		LongestStreak: streak.LongestStreak,
	}, nil
}

// GetStreak returns the user's streak as it stands today in their zone. The
// current streak is the effective value, so it reads 0 once a missed day can
// no longer be frozen even if no win has been logged since. Apart from the
// one-off recompute of a legacy row, it never writes.
func (s *Service) GetStreak(ctx context.Context, userID uuid.UUID) (*UserStreak, error) {
	loc, err := s.userLocation(ctx, userID)
	if err != nil {
		return nil, err
	}

	streak, err := s.repo.GetOrCreateStreak(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("fetching streak: %w", err)
	}
	if streak, err = s.ensureCurrentRules(ctx, streak, loc); err != nil {
		return nil, err
	}

	today := localDay(s.now(), loc)
	state := stateOf(streak)
	streak.CurrentStreak = effectiveStreak(state, today)
	streak.FreezeAvailableThisWeek = freezeAvailable(state, today)
	return streak, nil
}

// ListBadgesForUser returns all badge definitions with per-user earned status.
func (s *Service) ListBadgesForUser(ctx context.Context, userID uuid.UUID) ([]Badge, error) {
	return s.repo.ListBadgesWithEarnedStatus(ctx, userID)
}

// GetHeatmap returns daily activity counts for the specified number of past days.
func (s *Service) GetHeatmap(ctx context.Context, userID uuid.UUID, days int) ([]HeatmapEntry, error) {
	if days <= 0 {
		days = 365
	}
	return s.repo.GetHeatmap(ctx, userID, days)
}

// updateStreak applies a qualifying activity at the given instant to the
// user's streak, using the local calendar day in the user's zone.
func (s *Service) updateStreak(ctx context.Context, userID uuid.UUID, at time.Time) error {
	loc, err := s.userLocation(ctx, userID)
	if err != nil {
		return err
	}

	streak, err := s.repo.GetOrCreateStreak(ctx, userID)
	if err != nil {
		return fmt.Errorf("fetching streak: %w", err)
	}
	if _, err := s.ensureCurrentRules(ctx, streak, loc); err != nil {
		return err
	}

	day := localDay(at, loc)
	return s.repo.WithStreakLock(ctx, userID, func(st *UserStreak) (bool, error) {
		before := stateOf(st)
		after := advanceStreak(before, day)
		if after == before {
			return false, nil
		}
		after.applyTo(st)
		return true, nil
	})
}

// ensureCurrentRules converts a streak row written under the old rules (UTC
// days, any activity, no freeze) by replaying the user's wins through
// advanceStreak in their current zone. The longest streak keeps the higher of
// the stored and replayed values, so nobody loses a record, and badges are
// never touched. Rows already on the current rules are returned unchanged.
func (s *Service) ensureCurrentRules(ctx context.Context, streak *UserStreak, loc *time.Location) (*UserStreak, error) {
	if streak.RulesVersion >= streakRulesVersion {
		return streak, nil
	}

	// Read the wins before taking the row lock so the transaction holds a
	// single pooled connection.
	times, err := s.repo.WinCreatedTimes(ctx, streak.UserID)
	if err != nil {
		return nil, fmt.Errorf("fetching wins for streak recompute: %w", err)
	}

	var result UserStreak
	err = s.repo.WithStreakLock(ctx, streak.UserID, func(st *UserStreak) (bool, error) {
		if st.RulesVersion >= streakRulesVersion {
			// Another request converted the row first.
			result = *st
			return false, nil
		}
		recomputeStreak(st, times, loc)
		result = *st
		return true, nil
	})
	if err != nil {
		return nil, fmt.Errorf("recomputing streak: %w", err)
	}
	return &result, nil
}

// recomputeStreak replaces the streak fields of st with a replay of the given
// win times, keeping the higher longest streak, and marks the row current.
func recomputeStreak(st *UserStreak, winTimes []time.Time, loc *time.Location) {
	var replay streakState
	for _, t := range winTimes {
		replay = advanceStreak(replay, localDay(t, loc))
	}
	replay.Longest = max(replay.Longest, st.LongestStreak)
	replay.applyTo(st)
	st.RulesVersion = streakRulesVersion
}

// userLocation loads the user's stored zone, falling back to UTC when none is
// stored or the name cannot be loaded.
func (s *Service) userLocation(ctx context.Context, userID uuid.UUID) (*time.Location, error) {
	tz, err := s.repo.UserTimezone(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("fetching user timezone: %w", err)
	}
	return resolveLocation(tz), nil
}
