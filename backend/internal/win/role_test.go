package win

import (
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestParseJobFilter(t *testing.T) {
	id := uuid.New()
	tests := []struct {
		name     string
		raw      string
		wantID   *uuid.UUID
		wantNone bool
		wantErr  bool
	}{
		{"absent lists every win", "", nil, false, false},
		{"none lists unlinked wins", "none", nil, true, false},
		{"role id", id.String(), &id, false, false},
		{"none is case sensitive", "None", nil, false, true},
		{"padded none is not none", " none", nil, false, true},
		{"malformed id", "abc", nil, false, true},
		{"null is not none", "null", nil, false, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotID, gotNone, err := parseJobFilter(tc.raw)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
			if gotNone != tc.wantNone {
				t.Fatalf("none = %v, want %v", gotNone, tc.wantNone)
			}
			if (gotID == nil) != (tc.wantID == nil) || (gotID != nil && *gotID != *tc.wantID) {
				t.Fatalf("id = %v, want %v", gotID, tc.wantID)
			}
		})
	}
}

// The coverage rule itself lives in SQL and this package has no database
// tests, so this guards the safety properties of the statements instead: they
// are scoped to the user on both tables, only touch unlinked wins and only
// link wins covered by exactly one role.
func TestRoleBackfillStatementGuards(t *testing.T) {
	// The coverage CTE carries the same predicates, so the UPDATE's own copy
	// is checked on its own.
	_, updatePart, ok := strings.Cut(linkRolesSQL, "linked AS (")
	if !ok {
		t.Fatal("linkRolesSQL has no linked CTE")
	}
	tests := []struct {
		name  string
		sql   string
		guard string
	}{
		{"coverage only reads unlinked wins of the user", roleCoverageCTE, "WHERE w.user_id = $1 AND w.job_id IS NULL"},
		{"coverage only joins the user's own roles", roleCoverageCTE, "j.user_id = w.user_id"},
		{"open ended roles cover later dates", roleCoverageCTE, "j.end_date IS NULL OR j.end_date >= w.occurred_on"},
		{"preview counts single and multiple coverage", previewRoleBackfillSQL, "FILTER (WHERE roles = 1), COUNT(*) FILTER (WHERE roles > 1)"},
		{"update links only single coverage", linkRolesSQL, "c.roles = 1"},
		{"update never overwrites a link", linkRolesSQL, "w.user_id = $1 AND w.job_id IS NULL"},
		{"update only joins the user's own role", updatePart, "JOIN jobs j ON j.id = c.job_id AND j.user_id = $1"},
		{"update re-checks the start date on the written row", updatePart, "j.start_date <= w.occurred_on"},
		{"update re-checks the end date on the written row", updatePart, "j.end_date IS NULL OR j.end_date >= w.occurred_on"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if !strings.Contains(tc.sql, tc.guard) {
				t.Fatalf("statement lost guard %q:\n%s", tc.guard, tc.sql)
			}
		})
	}
}
