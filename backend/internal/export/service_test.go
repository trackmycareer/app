package export

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/trackmycareer/app/pkg/types"
)

func mustDate(t *testing.T, s string) types.Date {
	t.Helper()
	d, err := types.ParseDate(s)
	if err != nil {
		t.Fatalf("parsing date %q: %v", s, err)
	}
	return d
}

func TestWriteReviewPacketsMarkdown(t *testing.T) {
	start := mustDate(t, "2026-07-01")
	end := mustDate(t, "2026-09-30")

	minimal := exportPacket{
		Title:       "Q3 review",
		PeriodStart: start,
		PeriodEnd:   end,
		Template:    "brag_doc",
		ShareLinks:  []exportShareLink{},
	}
	full := exportPacket{
		Title:       "Mid year",
		PeriodStart: start,
		PeriodEnd:   end,
		Template:    "by_tag",
		Intro:       "A busy half.",
		Goals:       "Lead the migration.\nMentor two juniors.",
		ShareLinks:  []exportShareLink{{Label: "Manager"}, {Label: "Skip level"}},
	}

	tests := []struct {
		name    string
		packets []exportPacket
		want    string
	}{
		{name: "nil slice writes nothing", packets: nil, want: ""},
		{name: "empty slice writes nothing", packets: []exportPacket{}, want: ""},
		{
			name:    "minimal packet",
			packets: []exportPacket{minimal},
			want: "## Review Packets\n\n" +
				"### Q3 review\n\n" +
				"**Period:** 2026-07-01 to 2026-09-30\n" +
				"**Template:** brag_doc\n\n",
		},
		{
			name:    "intro, goals and share links are never written",
			packets: []exportPacket{full},
			want: "## Review Packets\n\n" +
				"### Mid year\n\n" +
				"**Period:** 2026-07-01 to 2026-09-30\n" +
				"**Template:** by_tag\n\n",
		},
		{
			name:    "two packets share one heading",
			packets: []exportPacket{full, minimal},
			want: "## Review Packets\n\n" +
				"### Mid year\n\n" +
				"**Period:** 2026-07-01 to 2026-09-30\n" +
				"**Template:** by_tag\n\n" +
				"### Q3 review\n\n" +
				"**Period:** 2026-07-01 to 2026-09-30\n" +
				"**Template:** brag_doc\n\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var b strings.Builder
			writeReviewPacketsMarkdown(&b, tt.packets)
			if got := b.String(); got != tt.want {
				t.Errorf("markdown mismatch\ngot:\n%q\nwant:\n%q", got, tt.want)
			}
		})
	}
}

// TestExportPacketJSONShape guards the export contract: empty child slices
// marshal as [], stored JSON passes through untouched, and no share link
// secret or source id can appear in the output.
func TestExportPacketJSONShape(t *testing.T) {
	created := time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC)
	rank := 1
	note := "Shipped early"
	roleLabel := "Senior Engineer, Acme"

	tests := []struct {
		name       string
		packet     exportPacket
		wantSubstr []string
		banned     []string
	}{
		{
			name: "packet without items or links",
			packet: exportPacket{
				Title:      "Empty",
				Document:   json.RawMessage(`{"title":"Empty"}`),
				Items:      []exportPacketItem{},
				ShareLinks: []exportShareLink{},
			},
			wantSubstr: []string{`"items":[]`, `"share_links":[]`, `"document":{"title":"Empty"}`},
			banned:     []string{"null", "token", "source_id"},
		},
		{
			name: "packet with an item and a link",
			packet: exportPacket{
				Title:    "Full",
				Document: json.RawMessage(`{"highlights":[]}`),
				Items: []exportPacketItem{{
					SourceType:    "win",
					Included:      true,
					HighlightRank: &rank,
					Note:          &note,
					Content:       json.RawMessage(`{"title":"Win"}`),
				}},
				ShareLinks: []exportShareLink{{Label: "Manager", CreatedAt: created, ExpiresAt: created, OpenCount: 3}},
			},
			wantSubstr: []string{
				`"highlight_rank":1`, `"note":"Shipped early"`, `"content":{"title":"Win"}`,
				`"label":"Manager"`, `"open_count":3`,
			},
			banned: []string{"token", "source_id", `"revoked_at"`, "role"},
		},
		{
			name: "packet limited to a role",
			packet: exportPacket{
				Title:      "Role",
				RoleLabel:  &roleLabel,
				Document:   json.RawMessage(`{}`),
				Items:      []exportPacketItem{},
				ShareLinks: []exportShareLink{},
			},
			wantSubstr: []string{`"role_label":"Senior Engineer, Acme"`},
			banned:     []string{"role_job_id", "role_deleted"},
		},
		{
			name: "packet whose role was deleted",
			packet: exportPacket{
				Title:       "Deleted role",
				RoleLabel:   &roleLabel,
				RoleDeleted: true,
				Document:    json.RawMessage(`{}`),
				Items:       []exportPacketItem{},
				ShareLinks:  []exportShareLink{},
			},
			wantSubstr: []string{`"role_label":"Senior Engineer, Acme"`, `"role_deleted":true`},
			banned:     []string{"role_job_id"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, err := json.Marshal(tt.packet)
			if err != nil {
				t.Fatalf("marshalling packet: %v", err)
			}
			got := string(out)
			for _, s := range tt.wantSubstr {
				if !strings.Contains(got, s) {
					t.Errorf("output missing %s\n%s", s, got)
				}
			}
			for _, s := range tt.banned {
				if strings.Contains(got, s) {
					t.Errorf("output must not contain %s\n%s", s, got)
				}
			}
		})
	}
}

func TestFormatSaving(t *testing.T) {
	i64 := func(n int64) *int64 { return &n }
	str := func(s string) *string { return &s }

	tests := []struct {
		name     string
		minor    *int64
		currency *string
		period   *string
		want     string
	}{
		{name: "no saving", minor: nil, currency: str("GBP"), period: str("annual"), want: ""},
		{name: "zero is not shown", minor: i64(0), currency: str("GBP"), want: ""},
		{name: "annual pounds", minor: i64(1200000), currency: str("GBP"), period: str("annual"), want: "£12,000 a year"},
		{name: "one off pounds", minor: i64(1200000), currency: str("GBP"), period: str("one_off"), want: "£12,000"},
		{name: "pence kept", minor: i64(125050), currency: str("EUR"), period: str("one_off"), want: "€1,250.50"},
		{name: "single penny", minor: i64(1), currency: str("USD"), want: "$0.01"},
		{name: "millions grouped", minor: i64(123456789000), currency: str("GBP"), want: "£1,234,567,890"},
		{name: "unknown currency uses code", minor: i64(50000), currency: str("CHF"), period: str("annual"), want: "CHF 500 a year"},
		{name: "missing currency is bare", minor: i64(999), currency: nil, want: "9.99"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := formatSaving(tt.minor, tt.currency, tt.period); got != tt.want {
				t.Errorf("formatSaving() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestLabelOr(t *testing.T) {
	tests := []struct {
		name   string
		labels map[string]string
		value  string
		want   string
	}{
		{"employment type", employmentTypeLabels, "full_time", "Full-time"},
		{"part time", employmentTypeLabels, "part_time", "Part-time"},
		{"work mode onsite", workModeLabels, "onsite", "On-site"},
		{"work mode hybrid", workModeLabels, "hybrid", "Hybrid"},
		{"work mode remote", workModeLabels, "remote", "Remote"},
		{"unknown value falls back", employmentTypeLabels, "apprenticeship", "apprenticeship"},
		{"empty value", workModeLabels, "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := labelOr(tt.labels, tt.value); got != tt.want {
				t.Errorf("labelOr(%q) = %q, want %q", tt.value, got, tt.want)
			}
		})
	}
}

func TestWeeklyPromptLine(t *testing.T) {
	paused := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	tests := []struct {
		name string
		wp   *exportWeeklyPrompt
		want string
	}{
		{"never set", nil, ""},
		{"off", &exportWeeklyPrompt{Weekday: 5, Slot: "afternoon"}, "Off"},
		{"on", &exportWeeklyPrompt{Enabled: true, Weekday: 5, Slot: "afternoon"}, "Fridays at 15:00"},
		{"paused", &exportWeeklyPrompt{Enabled: true, Weekday: 1, Slot: "morning", PausedAt: &paused}, "Mondays at 09:00 (paused)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := weeklyPromptLine(tt.wp); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestReviewCycleLine(t *testing.T) {
	next := mustDate(t, "2027-01-14")
	tests := []struct {
		name string
		job  exportJob
		want string
	}{
		{"no months", exportJob{ReviewMonths: []int{}}, ""},
		{"one month, reminders off", exportJob{ReviewMonths: []int{3}}, "March, reminders off"},
		{"two months", exportJob{ReviewMonths: []int{1, 7}, ReviewReminders: true}, "January and July, reminders on"},
		{"three months with a date", exportJob{ReviewMonths: []int{1, 4, 10}, ReviewNextDate: &next, ReviewReminders: true},
			"January, April and October, next on 14 January 2027, reminders on"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := reviewCycleLine(tt.job); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}
