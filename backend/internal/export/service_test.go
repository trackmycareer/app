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
			banned: []string{"token", "source_id", `"revoked_at"`},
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
