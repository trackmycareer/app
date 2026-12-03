package win

import (
	"errors"
	"fmt"
	"testing"
)

func strptr(s string) *string { return &s }
func i64ptr(n int64) *int64   { return &n }

func derefStr(s *string) string {
	if s == nil {
		return "<nil>"
	}
	return *s
}

func derefI64(n *int64) string {
	if n == nil {
		return "<nil>"
	}
	return fmt.Sprint(*n)
}

func TestNormaliseAndValidateSaving(t *testing.T) {
	tests := []struct {
		name         string
		in           Win
		wantErr      error
		wantMinor    *int64
		wantCurrency *string
		wantPeriod   *string
	}{
		{
			name:         "cost saving with explicit values",
			in:           Win{Category: "cost_saving", SavingMinor: i64ptr(1200000), SavingCurrency: strptr("USD"), SavingPeriod: strptr("annual")},
			wantMinor:    i64ptr(1200000),
			wantCurrency: strptr("USD"),
			wantPeriod:   strptr("annual"),
		},
		{
			name:         "currency and period default",
			in:           Win{Category: "cost_saving", SavingMinor: i64ptr(500)},
			wantMinor:    i64ptr(500),
			wantCurrency: strptr("GBP"),
			wantPeriod:   strptr("one_off"),
		},
		{
			name:         "blank currency and period default",
			in:           Win{Category: "cost_saving", SavingMinor: i64ptr(500), SavingCurrency: strptr("  "), SavingPeriod: strptr("")},
			wantMinor:    i64ptr(500),
			wantCurrency: strptr("GBP"),
			wantPeriod:   strptr("one_off"),
		},
		{
			name:         "currency is trimmed and uppercased",
			in:           Win{Category: "cost_saving", SavingMinor: i64ptr(1), SavingCurrency: strptr(" eur ")},
			wantMinor:    i64ptr(1),
			wantCurrency: strptr("EUR"),
			wantPeriod:   strptr("one_off"),
		},
		{
			name:         "maximum amount accepted",
			in:           Win{Category: "cost_saving", SavingMinor: i64ptr(maxSavingMinor)},
			wantMinor:    i64ptr(maxSavingMinor),
			wantCurrency: strptr("GBP"),
			wantPeriod:   strptr("one_off"),
		},
		{
			name:    "zero amount rejected",
			in:      Win{Category: "cost_saving", SavingMinor: i64ptr(0)},
			wantErr: ErrInvalidSavingAmount,
		},
		{
			name:    "negative amount rejected",
			in:      Win{Category: "cost_saving", SavingMinor: i64ptr(-100)},
			wantErr: ErrInvalidSavingAmount,
		},
		{
			name:    "amount over cap rejected",
			in:      Win{Category: "cost_saving", SavingMinor: i64ptr(maxSavingMinor + 1)},
			wantErr: ErrInvalidSavingAmount,
		},
		{
			name:    "currency too short",
			in:      Win{Category: "cost_saving", SavingMinor: i64ptr(100), SavingCurrency: strptr("US")},
			wantErr: ErrInvalidCurrency,
		},
		{
			name:    "currency with a digit",
			in:      Win{Category: "cost_saving", SavingMinor: i64ptr(100), SavingCurrency: strptr("US1")},
			wantErr: ErrInvalidCurrency,
		},
		{
			name:    "currency with non ASCII letters",
			in:      Win{Category: "cost_saving", SavingMinor: i64ptr(100), SavingCurrency: strptr("ÉUR")},
			wantErr: ErrInvalidCurrency,
		},
		{
			name:    "unknown period",
			in:      Win{Category: "cost_saving", SavingMinor: i64ptr(100), SavingPeriod: strptr("monthly")},
			wantErr: ErrInvalidSavingPeriod,
		},
		{
			name: "null amount clears currency and period",
			in:   Win{Category: "cost_saving", SavingCurrency: strptr("USD"), SavingPeriod: strptr("annual")},
		},
		{
			name: "other category nulls saving",
			in:   Win{Category: "shipped_feature", SavingMinor: i64ptr(100), SavingCurrency: strptr("GBP"), SavingPeriod: strptr("annual")},
		},
		{
			name: "other category ignores invalid saving",
			in:   Win{Category: "general", SavingMinor: i64ptr(-5), SavingCurrency: strptr("nope"), SavingPeriod: strptr("weekly")},
		},
		{
			name:    "invalid category rejected",
			in:      Win{Category: "bogus"},
			wantErr: ErrInvalidCategory,
		},
		{
			name:    "empty category rejected",
			in:      Win{Category: ""},
			wantErr: ErrInvalidCategory,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := tt.in
			err := normaliseAndValidate(&w)

			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("error = %v, want %v", err, tt.wantErr)
				}
				if !isClientError(err) {
					t.Errorf("isClientError(%v) = false, want true", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if derefI64(w.SavingMinor) != derefI64(tt.wantMinor) {
				t.Errorf("saving_minor = %s, want %s", derefI64(w.SavingMinor), derefI64(tt.wantMinor))
			}
			if derefStr(w.SavingCurrency) != derefStr(tt.wantCurrency) {
				t.Errorf("saving_currency = %s, want %s", derefStr(w.SavingCurrency), derefStr(tt.wantCurrency))
			}
			if derefStr(w.SavingPeriod) != derefStr(tt.wantPeriod) {
				t.Errorf("saving_period = %s, want %s", derefStr(w.SavingPeriod), derefStr(tt.wantPeriod))
			}
		})
	}
}

// A win moved off cost_saving on update must lose its saving, otherwise the
// row would break the table's CHECK constraint.
func TestCategoryChangeClearsSaving(t *testing.T) {
	w := Win{Category: "cost_saving", SavingMinor: i64ptr(1000)}
	if err := normaliseAndValidate(&w); err != nil {
		t.Fatalf("first pass: %v", err)
	}
	if w.SavingCurrency == nil || w.SavingPeriod == nil {
		t.Fatalf("expected defaults to be applied, got %s %s", derefStr(w.SavingCurrency), derefStr(w.SavingPeriod))
	}

	w.Category = "process_improvement"
	if err := normaliseAndValidate(&w); err != nil {
		t.Fatalf("second pass: %v", err)
	}
	if w.SavingMinor != nil || w.SavingCurrency != nil || w.SavingPeriod != nil {
		t.Errorf("saving not cleared: %s %s %s", derefI64(w.SavingMinor), derefStr(w.SavingCurrency), derefStr(w.SavingPeriod))
	}
}

func TestNormaliseDescription(t *testing.T) {
	tests := []struct {
		name string
		in   *string
		want *string
	}{
		{name: "nil stays nil", in: nil, want: nil},
		{name: "empty becomes nil", in: strptr(""), want: nil},
		{name: "whitespace becomes nil", in: strptr(" \n\t "), want: nil},
		{name: "text is kept as written", in: strptr("  Shipped it\n"), want: strptr("  Shipped it\n")},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := normaliseDescription(tt.in)
			if derefStr(got) != derefStr(tt.want) {
				t.Errorf("normaliseDescription() = %q, want %q", derefStr(got), derefStr(tt.want))
			}
		})
	}
}

func TestNormaliseAndValidateClearsDescription(t *testing.T) {
	w := Win{Category: "general", Description: strptr("   ")}
	if err := normaliseAndValidate(&w); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if w.Description != nil {
		t.Errorf("description = %q, want nil", *w.Description)
	}
}

func TestIsClientError(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{name: "job not found", err: ErrJobNotFound, want: true},
		{name: "wrapped category", err: fmt.Errorf("%w: x", ErrInvalidCategory), want: true},
		{name: "database failure", err: errors.New("inserting win: connection reset"), want: false},
		{name: "nil", err: nil, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isClientError(tt.err); got != tt.want {
				t.Errorf("isClientError(%v) = %v, want %v", tt.err, got, tt.want)
			}
		})
	}
}
