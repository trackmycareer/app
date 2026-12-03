package workingtime

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
)

func f(v float64) *float64 { return &v }

func TestValidate(t *testing.T) {
	tests := []struct {
		name    string
		in      Input
		want    WorkingTime
		wantMsg string
	}{
		{"defaults", Input{f(260), f(1950), f(52)}, Defaults, ""},
		{"lower bounds", Input{f(1), f(1), f(1)}, WorkingTime{1, 1, 1}, ""},
		{"upper bounds", Input{f(366), f(8784), f(53)}, WorkingTime{366, 8784, 53}, ""},
		{"one decimal hours", Input{f(220), f(1462.5), f(44)}, WorkingTime{220, 1462.5, 44}, ""},
		{"awkward binary decimal", Input{f(260), f(1950.1), f(52)}, WorkingTime{260, 1950.1, 52}, ""},
		{"trailing zero decimal", Input{f(260), f(1950.0), f(52)}, Defaults, ""},

		{"days missing", Input{nil, f(1950), f(52)}, WorkingTime{}, msgDaysRequired},
		{"hours missing", Input{f(260), nil, f(52)}, WorkingTime{}, msgHoursRequired},
		{"weeks missing", Input{f(260), f(1950), nil}, WorkingTime{}, msgWeeksRequired},
		{"all missing reports days first", Input{}, WorkingTime{}, msgDaysRequired},

		{"days zero", Input{f(0), f(1950), f(52)}, WorkingTime{}, msgDaysRange},
		{"days negative", Input{f(-5), f(1950), f(52)}, WorkingTime{}, msgDaysRange},
		{"days above max", Input{f(367), f(1950), f(52)}, WorkingTime{}, msgDaysRange},
		{"days fractional", Input{f(260.5), f(1950), f(52)}, WorkingTime{}, msgDaysRange},

		{"hours zero", Input{f(260), f(0), f(52)}, WorkingTime{}, msgHoursRange},
		{"hours below one", Input{f(260), f(0.9), f(52)}, WorkingTime{}, msgHoursRange},
		{"hours negative", Input{f(260), f(-1950), f(52)}, WorkingTime{}, msgHoursRange},
		{"hours above max", Input{f(260), f(8784.1), f(52)}, WorkingTime{}, msgHoursRange},
		{"hours two decimals", Input{f(260), f(1462.55), f(52)}, WorkingTime{}, msgHoursRange},
		{"hours tiny fraction", Input{f(260), f(1950.01), f(52)}, WorkingTime{}, msgHoursRange},

		{"weeks zero", Input{f(260), f(1950), f(0)}, WorkingTime{}, msgWeeksRange},
		{"weeks above max", Input{f(260), f(1950), f(54)}, WorkingTime{}, msgWeeksRange},
		{"weeks fractional", Input{f(260), f(1950), f(52.5)}, WorkingTime{}, msgWeeksRange},

		{"first failure wins", Input{f(0), f(0), f(0)}, WorkingTime{}, msgDaysRange},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := validate(tt.in)
			if tt.wantMsg != "" {
				var ve *ValidationError
				if !errors.As(err, &ve) {
					t.Fatalf("err = %v, want ValidationError", err)
				}
				if ve.Message != tt.wantMsg {
					t.Errorf("message = %q, want %q", ve.Message, tt.wantMsg)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestHoursTenthsRoundTrip(t *testing.T) {
	tests := []struct {
		hours  float64
		tenths int
	}{
		{1, 10},
		{1950, 19500},
		{1462.5, 14625},
		{1950.1, 19501},
		{8784, 87840},
	}
	for _, tt := range tests {
		if got := hoursToTenths(tt.hours); got != tt.tenths {
			t.Errorf("hoursToTenths(%v) = %d, want %d", tt.hours, got, tt.tenths)
		}
		if got := tenthsToHours(tt.tenths); got != tt.hours {
			t.Errorf("tenthsToHours(%d) = %v, want %v", tt.tenths, got, tt.hours)
		}
	}
}

func TestServiceGet(t *testing.T) {
	ctx := context.Background()
	user := uuid.New()
	dbErr := errors.New("connection refused")

	tests := []struct {
		name    string
		setup   func(*fakeRepo)
		want    WorkingTime
		wantErr error
	}{
		{"never saved returns defaults", func(*fakeRepo) {}, Defaults, nil},
		{
			"saved values returned",
			func(r *fakeRepo) { r.rows[user] = storedRow{220, 14625, 44} },
			WorkingTime{220, 1462.5, 44},
			nil,
		},
		{
			"another user's row is ignored",
			func(r *fakeRepo) { r.rows[uuid.New()] = storedRow{100, 1000, 20} },
			Defaults,
			nil,
		},
		{"repository error is wrapped", func(r *fakeRepo) { r.getErr = dbErr }, WorkingTime{}, dbErr},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newFakeRepo()
			tt.setup(r)
			got, err := NewService(r).Get(ctx, user)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("err = %v, want wrapping %v", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
			if r.upserts != 0 {
				t.Errorf("Get wrote %d rows, want none", r.upserts)
			}
		})
	}
}

func TestServiceUpdate(t *testing.T) {
	ctx := context.Background()
	user := uuid.New()

	t.Run("saves and replaces", func(t *testing.T) {
		r := newFakeRepo()
		svc := NewService(r)
		if _, err := svc.Update(ctx, user, Input{f(220), f(1462.5), f(44)}); err != nil {
			t.Fatalf("first save: %v", err)
		}
		got, err := svc.Update(ctx, user, Input{f(200), f(1500), f(40)})
		if err != nil {
			t.Fatalf("second save: %v", err)
		}
		want := WorkingTime{200, 1500, 40}
		if got != want {
			t.Errorf("got %+v, want %+v", got, want)
		}
		if row := r.rows[user]; row != (storedRow{200, 15000, 40}) {
			t.Errorf("stored %+v", row)
		}
		if read, _ := svc.Get(ctx, user); read != want {
			t.Errorf("Get after update = %+v, want %+v", read, want)
		}
	})

	t.Run("invalid input is not saved", func(t *testing.T) {
		r := newFakeRepo()
		_, err := NewService(r).Update(ctx, user, Input{f(400), f(1950), f(52)})
		var ve *ValidationError
		if !errors.As(err, &ve) {
			t.Fatalf("err = %v, want ValidationError", err)
		}
		if r.upserts != 0 {
			t.Errorf("repository called %d times, want 0", r.upserts)
		}
	})

	t.Run("repository error is wrapped and not a validation error", func(t *testing.T) {
		dbErr := errors.New("connection refused")
		r := newFakeRepo()
		r.upsertErr = dbErr
		_, err := NewService(r).Update(ctx, user, Input{f(260), f(1950), f(52)})
		if !errors.Is(err, dbErr) {
			t.Fatalf("err = %v, want wrapping %v", err, dbErr)
		}
		var ve *ValidationError
		if errors.As(err, &ve) {
			t.Error("database failure reported as a validation error")
		}
	})
}
