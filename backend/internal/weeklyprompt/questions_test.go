package weeklyprompt

import (
	"testing"
	"time"
)

func TestQuestionsForWeek(t *testing.T) {
	week49 := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC) // ISO 2026-W49
	week50 := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)  // ISO 2026-W50
	week53 := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC) // ISO 2026-W53

	tests := []struct {
		name      string
		weekStart time.Time
		first     string
	}{
		{"odd week starts half way", week49, "leadership_moment"},
		{"even week starts at the top", week50, "positive_feedback"},
		{"week 53", week53, "leadership_moment"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			qs := questionsForWeek(tt.weekStart)
			if len(qs) != 3 {
				t.Fatalf("got %d questions", len(qs))
			}
			if qs[0].Category != tt.first {
				t.Errorf("first = %s, want %s", qs[0].Category, tt.first)
			}
			seen := map[string]bool{}
			for _, q := range qs {
				if seen[q.Category] {
					t.Errorf("duplicate question %s", q.Category)
				}
				seen[q.Category] = true
			}
		})
	}

	a, b := questionsForWeek(week49), questionsForWeek(week50)
	for i := range a {
		if a[i] == b[i] {
			t.Error("consecutive weeks should rotate the questions")
		}
	}
}

// The frontend's quick add maps these categories to questions, so every
// category must be unique and the pool must stay at six.
func TestQuestionPoolShape(t *testing.T) {
	if len(questionPool) != 6 {
		t.Fatalf("pool has %d questions, want 6", len(questionPool))
	}
	seen := map[string]bool{}
	for _, q := range questionPool {
		if q.Text == "" || q.Category == "" || seen[q.Category] {
			t.Errorf("bad or duplicate question %+v", q)
		}
		seen[q.Category] = true
	}
}
