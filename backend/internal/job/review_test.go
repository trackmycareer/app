package job

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/trackmycareer/app/pkg/types"
)

// date parses a constant test date; a typo shows up as a failing case.
func date(s string) *types.Date {
	d, _ := types.ParseDate(s)
	return &d
}

func TestNormaliseReview(t *testing.T) {
	today := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)

	tests := []struct {
		name       string
		in         Review
		want       Review
		wantErrMsg string
	}{
		{
			name: "empty is no cycle",
			in:   Review{},
			want: Review{Months: []int{}},
		},
		{
			name: "months are sorted and de-duplicated",
			in:   Review{Reminders: true, Months: []int{7, 1, 7, 1}},
			want: Review{Reminders: true, Months: []int{1, 7}},
		},
		{
			name: "all twelve months",
			in:   Review{Reminders: true, Months: []int{12, 11, 10, 9, 8, 7, 6, 5, 4, 3, 2, 1}},
			want: Review{Reminders: true, Months: []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12}},
		},
		{
			name:       "more than twelve entries",
			in:         Review{Months: []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 1}},
			wantErrMsg: "choose at most 12 review months",
		},
		{
			name:       "month zero",
			in:         Review{Months: []int{0}},
			wantErrMsg: "review months must be between 1 and 12",
		},
		{
			name:       "month thirteen",
			in:         Review{Months: []int{13}},
			wantErrMsg: "review months must be between 1 and 12",
		},
		{
			name:       "negative month",
			in:         Review{Months: []int{-1}},
			wantErrMsg: "review months must be between 1 and 12",
		},
		{
			name:       "reminders on with no months",
			in:         Review{Reminders: true},
			wantErrMsg: "choose at least one review month",
		},
		{
			name: "reminders off keeps months",
			in:   Review{Reminders: false, Months: []int{3}},
			want: Review{Months: []int{3}},
		},
		{
			name: "past next date is accepted",
			in:   Review{Reminders: true, Months: []int{1}, NextDate: date("2026-11-01")},
			want: Review{Reminders: true, Months: []int{1}, NextDate: date("2026-11-01")},
		},
		{
			name: "next date exactly three years ahead",
			in:   Review{Reminders: true, Months: []int{1}, NextDate: date("2029-12-04")},
			want: Review{Reminders: true, Months: []int{1}, NextDate: date("2029-12-04")},
		},
		{
			name:       "next date beyond three years",
			in:         Review{Reminders: true, Months: []int{1}, NextDate: date("2029-12-05")},
			wantErrMsg: "next review date must be within 3 years",
		},
		{
			name: "zero next date is no date",
			in:   Review{Months: []int{1}, NextDate: &types.Date{}},
			want: Review{Months: []int{1}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NormaliseReview(tt.in, today)
			if tt.wantErrMsg != "" {
				var ve *ValidationError
				if !errors.As(err, &ve) {
					t.Fatalf("want ValidationError %q, got %v", tt.wantErrMsg, err)
				}
				if ve.Error() != tt.wantErrMsg {
					t.Fatalf("message = %q, want %q", ve.Error(), tt.wantErrMsg)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got.Reminders != tt.want.Reminders || !reflect.DeepEqual(got.Months, tt.want.Months) {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
			if (got.NextDate == nil) != (tt.want.NextDate == nil) ||
				(got.NextDate != nil && got.NextDate.String() != tt.want.NextDate.String()) {
				t.Errorf("next date = %v, want %v", got.NextDate, tt.want.NextDate)
			}
		})
	}
}

func TestUpdateJobRequestTriState(t *testing.T) {
	tests := []struct {
		name          string
		body          string
		wantErr       bool
		wantEndSet    bool
		wantEnd       string // "" means nil after clearZeroDate
		wantReviewSet bool
		wantReviewNil bool
	}{
		{name: "absent keys leave fields unchanged", body: `{"title":"x"}`},
		{name: "null end date clears it", body: `{"end_date":null}`, wantEndSet: true},
		{name: "empty end date clears it", body: `{"end_date":""}`, wantEndSet: true},
		{name: "end date value", body: `{"end_date":"2026-01-31"}`, wantEndSet: true, wantEnd: "2026-01-31"},
		{name: "malformed end date", body: `{"end_date":"31/01/2026"}`, wantErr: true},
		{name: "null review resets it", body: `{"review":null}`, wantReviewSet: true, wantReviewNil: true},
		{name: "review object replaces it", body: `{"review":{"reminders":true,"months":[1,7],"next_date":null}}`, wantReviewSet: true},
		{name: "fractional month is invalid", body: `{"review":{"reminders":true,"months":[1.5]}}`, wantErr: true},
		{name: "string month is invalid", body: `{"review":{"months":["1"]}}`, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var req updateJobRequest
			err := json.Unmarshal([]byte(tt.body), &req)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected an error")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if req.EndDate.Set != tt.wantEndSet {
				t.Errorf("end_date set = %v, want %v", req.EndDate.Set, tt.wantEndSet)
			}
			end := clearZeroDate(req.EndDate.Value)
			gotEnd := ""
			if end != nil {
				gotEnd = end.String()
			}
			if gotEnd != tt.wantEnd {
				t.Errorf("end_date = %q, want %q", gotEnd, tt.wantEnd)
			}
			if req.Review.Set != tt.wantReviewSet {
				t.Errorf("review set = %v, want %v", req.Review.Set, tt.wantReviewSet)
			}
			if tt.wantReviewSet && (req.Review.Value == nil) != tt.wantReviewNil {
				t.Errorf("review nil = %v, want %v", req.Review.Value == nil, tt.wantReviewNil)
			}
		})
	}
}

// A null review on PUT means "reset", which must produce an empty cycle with
// a non-nil months slice so the column's NOT NULL holds and JSON stays [].
func TestNilReviewRequestIsEmptyCycle(t *testing.T) {
	var r *reviewRequest
	got := r.toReview()
	if got.Reminders || got.Months == nil || len(got.Months) != 0 || got.NextDate != nil {
		t.Errorf("got %+v, want an empty cycle", got)
	}
}

// The response contract requires review and its months to always be present.
func TestJobJSONAlwaysHasReview(t *testing.T) {
	j := Job{Review: EmptyReview()}
	b, err := json.Marshal(j)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	if string(m["review"]) != `{"reminders":false,"months":[],"next_date":null}` {
		t.Errorf("review = %s", m["review"])
	}
	if string(m["review_discovery_dismissed"]) != "false" {
		t.Errorf("review_discovery_dismissed = %s", m["review_discovery_dismissed"])
	}
	if string(m["end_date"]) != "null" {
		t.Errorf("end_date = %s, want null", m["end_date"])
	}
}

func TestMonthsToDBNeverNil(t *testing.T) {
	if monthsToDB(nil) == nil {
		t.Fatal("monthsToDB(nil) must be an empty slice, not nil")
	}
	if got := monthsFromDB([]int16{1, 7}); !reflect.DeepEqual(got, []int{1, 7}) {
		t.Errorf("monthsFromDB = %v", got)
	}
}
