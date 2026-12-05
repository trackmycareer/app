package review

import "testing"

func TestRelativePhrase(t *testing.T) {
	tests := []struct {
		days int
		want string
	}{
		{-1, "today"},
		{0, "today"},
		{1, "tomorrow"},
		{2, "in 2 days"},
		{13, "in 13 days"},
		{14, "in 2 weeks"},
		{17, "in 2 weeks"},
		{18, "in 3 weeks"}, // 2.57 rounds up
		{28, "in 4 weeks"},
		{42, "in 6 weeks"},
	}
	for _, tt := range tests {
		if got := RelativePhrase(tt.days); got != tt.want {
			t.Errorf("RelativePhrase(%d) = %q, want %q", tt.days, got, tt.want)
		}
	}
}

func TestMonthLabelAndBritishDate(t *testing.T) {
	if got := MonthLabel(d("2027-01-20")); got != "January review" {
		t.Errorf("MonthLabel = %q", got)
	}
	if got := BritishDate(d("2027-01-01")); got != "1 January 2027" {
		t.Errorf("BritishDate = %q", got)
	}
}
