package win

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/trackmycareer/app/pkg/types"
)

var validCategories = []string{
	"shipped_feature", "positive_feedback", "process_improvement",
	"cost_saving", "leadership_moment", "general",
	"project", "publication", "membership",
}

const (
	costSavingCategory = "cost_saving"
	defaultCurrency    = "GBP"
	defaultPeriod      = "one_off"
	// maxSavingMinor (100 billion in major units) is far beyond any real saving
	// but keeps values well inside what clients can represent exactly.
	maxSavingMinor int64 = 10_000_000_000_000
	// backfillTimeout bounds the bulk role backfill, which touches every
	// unlinked win the user has.
	backfillTimeout = 15 * time.Second
)

// Validation and ownership errors. Their messages are safe to return to the
// client, so the handler maps them to 400 with err.Error().
var (
	ErrInvalidCategory     = errors.New("invalid category")
	ErrInvalidSavingAmount = errors.New("saving_minor must be greater than 0 and at most 10000000000000")
	ErrInvalidCurrency     = errors.New("saving_currency must be a 3-letter ISO code")
	ErrInvalidSavingPeriod = errors.New("saving_period must be one_off or annual")
	ErrJobNotFound         = errors.New("job not found")
	// ErrRolesChanged means a role was deleted while the backfill ran. Nothing
	// was linked, so the client can simply try again (409).
	ErrRolesChanged = errors.New("your roles changed while linking wins, so nothing was linked; please try again")
)

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) List(ctx context.Context, userID uuid.UUID, params ListParams) ([]Win, int, error) {
	if params.Category != "" && !isValidCategory(params.Category) {
		return nil, 0, fmt.Errorf("%w: %s", ErrInvalidCategory, params.Category)
	}
	return s.repo.List(ctx, userID, params)
}

func (s *Service) GetByID(ctx context.Context, userID, winID uuid.UUID) (Win, error) {
	return s.repo.GetByID(ctx, userID, winID)
}

func (s *Service) Create(ctx context.Context, w *Win, tagIDs []uuid.UUID) error {
	if w.OccurredOn.IsZero() {
		w.OccurredOn = types.Today()
	}
	if w.Category == "" {
		w.Category = "general"
	}
	if err := normaliseAndValidate(w); err != nil {
		return err
	}
	w.ID = uuid.New()
	return s.repo.Create(ctx, w, tagIDs)
}

// Update expects w to be the stored win with the request's changes already
// applied, so an empty category means the request cleared it, which is invalid.
func (s *Service) Update(ctx context.Context, w *Win, tagIDs []uuid.UUID) error {
	if err := normaliseAndValidate(w); err != nil {
		return err
	}
	return s.repo.Update(ctx, w, tagIDs)
}

func (s *Service) PreviewRoleBackfill(ctx context.Context, userID uuid.UUID) (RoleBackfillPreview, error) {
	ctx, cancel := context.WithTimeout(ctx, backfillTimeout)
	defer cancel()
	return s.repo.PreviewRoleBackfill(ctx, userID)
}

// RoleBackfill links each unlinked win to the single role covering its date.
// Wins covered by two or more roles, and wins already linked, are untouched.
func (s *Service) RoleBackfill(ctx context.Context, userID uuid.UUID) (RoleBackfillResult, error) {
	ctx, cancel := context.WithTimeout(ctx, backfillTimeout)
	defer cancel()
	return s.repo.LinkRoles(ctx, userID)
}

func (s *Service) Delete(ctx context.Context, userID, winID uuid.UUID) error {
	return s.repo.Delete(ctx, userID, winID)
}

// normaliseAndValidate applies the rules shared by create and update. Saving
// fields only survive on cost_saving wins, and currency and period are tied to
// the amount, so the stored row always satisfies the table's CHECK constraints.
func normaliseAndValidate(w *Win) error {
	if !isValidCategory(w.Category) {
		return fmt.Errorf("%w: %s", ErrInvalidCategory, w.Category)
	}

	w.Description = normaliseDescription(w.Description)

	if w.Category != costSavingCategory || w.SavingMinor == nil {
		w.SavingMinor = nil
		w.SavingCurrency = nil
		w.SavingPeriod = nil
		return nil
	}

	if *w.SavingMinor <= 0 || *w.SavingMinor > maxSavingMinor {
		return ErrInvalidSavingAmount
	}

	currency := defaultCurrency
	if w.SavingCurrency != nil {
		if c := strings.ToUpper(strings.TrimSpace(*w.SavingCurrency)); c != "" {
			currency = c
		}
	}
	if !isValidCurrency(currency) {
		return ErrInvalidCurrency
	}
	w.SavingCurrency = &currency

	period := defaultPeriod
	if w.SavingPeriod != nil {
		if p := strings.ToLower(strings.TrimSpace(*w.SavingPeriod)); p != "" {
			period = p
		}
	}
	if period != "one_off" && period != "annual" {
		return ErrInvalidSavingPeriod
	}
	w.SavingPeriod = &period

	return nil
}

// normaliseDescription stores an empty or whitespace-only description as NULL,
// which is how clients clear it.
func normaliseDescription(d *string) *string {
	if d == nil || strings.TrimSpace(*d) == "" {
		return nil
	}
	return d
}

func isValidCurrency(c string) bool {
	if len(c) != 3 {
		return false
	}
	for _, r := range c {
		if r < 'A' || r > 'Z' {
			return false
		}
	}
	return true
}

func isValidCategory(cat string) bool {
	for _, v := range validCategories {
		if v == cat {
			return true
		}
	}
	return false
}

// isClientError reports whether err is a validation or ownership failure that
// should reach the client as a 400 rather than be logged as a 500.
func isClientError(err error) bool {
	return errors.Is(err, ErrInvalidCategory) ||
		errors.Is(err, ErrInvalidSavingAmount) ||
		errors.Is(err, ErrInvalidCurrency) ||
		errors.Is(err, ErrInvalidSavingPeriod) ||
		errors.Is(err, ErrJobNotFound)
}
