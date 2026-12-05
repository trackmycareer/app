package search

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

var testUser = uuid.MustParse("11111111-1111-1111-1111-111111111111")

func date(s string) time.Time {
	t, err := time.Parse(dateLayout, s)
	if err != nil {
		panic(err)
	}
	return t
}

func strPtr(s string) *string { return &s }

func winRows(n int) []hitRow {
	out := make([]hitRow, n)
	for i := range out {
		out[i] = winRow{ID: uuid.New(), Title: "Kubernetes rollout", Category: "general", OccurredOn: date("2026-03-14")}
	}
	return out
}

func skillRows(n int) []hitRow {
	out := make([]hitRow, n)
	for i := range out {
		out[i] = skillRow{ID: uuid.New(), Name: "Kubernetes", Proficiency: 3}
	}
	return out
}

func tagRows(n int) []hitRow {
	out := make([]hitRow, n)
	for i := range out {
		out[i] = tagRow{ID: uuid.New(), Name: "kubernetes", Colour: "#5a7a62", WinCount: 4}
	}
	return out
}

func TestResultsValidation(t *testing.T) {
	tagID := "9c1d2e3f-0000-4000-8000-000000000001"
	words17 := strings.Repeat("word ", 17)

	tests := []struct {
		name    string
		params  ResultsParams
		wantMsg string
	}{
		{"q missing", ResultsParams{}, "q must be at least 2 characters"},
		{"q blank", ResultsParams{Q: "   "}, "q must be at least 2 characters"},
		{"q one rune", ResultsParams{Q: "k"}, "q must be at least 2 characters"},
		{"q too long", ResultsParams{Q: strings.Repeat("a", 201)}, "q must be at most 200 characters"},
		{"q invalid UTF-8", ResultsParams{Q: "ab\xff"}, "q must be valid UTF-8"},
		{"q too many words", ResultsParams{Q: words17}, "q can have at most 16 words or phrases"},
		{"unknown type", ResultsParams{Q: "kube", Type: "wins"}, typeListError},
		{"type is case sensitive", ResultsParams{Q: "kube", Type: "WIN"}, typeListError},
		{"date_from not a date", ResultsParams{Q: "kube", DateFrom: "yesterday"}, "date_from must be a date in YYYY-MM-DD format"},
		{"date_from bad month", ResultsParams{Q: "kube", DateFrom: "2026-13-01"}, "date_from must be a date in YYYY-MM-DD format"},
		{"date_from short form", ResultsParams{Q: "kube", DateFrom: "2026-1-5"}, "date_from must be a date in YYYY-MM-DD format"},
		{"date_from with time", ResultsParams{Q: "kube", DateFrom: "2026-01-05T00:00:00Z"}, "date_from must be a date in YYYY-MM-DD format"},
		{"date_to slashes", ResultsParams{Q: "kube", DateTo: "2026/01/01"}, "date_to must be a date in YYYY-MM-DD format"},
		{"date_to impossible day", ResultsParams{Q: "kube", DateTo: "2026-02-30"}, "date_to must be a date in YYYY-MM-DD format"},
		{"date_from after date_to", ResultsParams{Q: "kube", DateFrom: "2026-06-01", DateTo: "2026-01-01"}, "date_from must be on or before date_to"},
		{"unknown category", ResultsParams{Q: "kube", Type: "win", Category: "bogus"}, "category is invalid"},
		{"category without type", ResultsParams{Q: "kube", Category: "general"}, "category and tag filter wins only; set type=win"},
		{"category with another type", ResultsParams{Q: "kube", Type: "job", Category: "general"}, "category and tag filter wins only; set type=win"},
		{"malformed tag", ResultsParams{Q: "kube", Type: "win", Tag: "not-a-uuid"}, "tag must be a tag id"},
		{"tag without hyphens", ResultsParams{Q: "kube", Type: "win", Tag: strings.ReplaceAll(tagID, "-", "")}, "tag must be a tag id"},
		{"tag with another type", ResultsParams{Q: "kube", Type: "skill", Tag: tagID}, "category and tag filter wins only; set type=win"},
		{"tag without type", ResultsParams{Q: "kube", Tag: tagID}, "category and tag filter wins only; set type=win"},
		{"unknown sort", ResultsParams{Q: "kube", Sort: "oldest"}, "sort must be relevance or newest"},
		{"limit 0", ResultsParams{Q: "kube", Limit: "0"}, "limit must be between 1 and 50"},
		{"limit 51", ResultsParams{Q: "kube", Limit: "51"}, "limit must be between 1 and 50"},
		{"limit negative", ResultsParams{Q: "kube", Limit: "-1"}, "limit must be between 1 and 50"},
		{"limit not a number", ResultsParams{Q: "kube", Limit: "ten"}, "limit must be between 1 and 50"},
		{"limit float", ResultsParams{Q: "kube", Limit: "2.5"}, "limit must be between 1 and 50"},
		{"offset 1001", ResultsParams{Q: "kube", Offset: "1001"}, "offset must be between 0 and 1000"},
		{"offset negative", ResultsParams{Q: "kube", Offset: "-1"}, "offset must be between 0 and 1000"},
		{"offset not a number", ResultsParams{Q: "kube", Offset: "x"}, "offset must be between 0 and 1000"},
		{"offset overflow", ResultsParams{Q: "kube", Offset: "99999999999999999999"}, "offset must be between 0 and 1000"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fs := newFakeStore()
			_, err := NewService(fs).Results(context.Background(), testUser, tt.params)
			var ve *ValidationError
			if !errors.As(err, &ve) {
				t.Fatalf("want a ValidationError, got %v", err)
			}
			if ve.Message != tt.wantMsg {
				t.Fatalf("message = %q, want %q", ve.Message, tt.wantMsg)
			}
			if strings.Contains(ve.Message, "kube") {
				t.Fatal("message echoes the query")
			}
			if len(fs.calls) != 0 {
				t.Fatalf("store called on invalid input: %v", fs.calls)
			}
		})
	}
}

func TestResultsValidBoundaries(t *testing.T) {
	tagID := "9c1d2e3f-0000-4000-8000-000000000001"
	tests := []struct {
		name   string
		params ResultsParams
		check  func(t *testing.T, q pageQuery)
	}{
		{"defaults", ResultsParams{Q: "kube", Type: "win"}, func(t *testing.T, q pageQuery) {
			if q.Limit != 20 || q.Offset != 0 || q.Sort != SortRelevance {
				t.Fatalf("defaults wrong: %+v", q)
			}
		}},
		{"limit 1", ResultsParams{Q: "kube", Type: "win", Limit: "1"}, func(t *testing.T, q pageQuery) {
			if q.Limit != 1 {
				t.Fatalf("limit %d", q.Limit)
			}
		}},
		{"limit 50", ResultsParams{Q: "kube", Type: "win", Limit: "50"}, func(t *testing.T, q pageQuery) {
			if q.Limit != 50 {
				t.Fatalf("limit %d", q.Limit)
			}
		}},
		{"offset 1000", ResultsParams{Q: "kube", Type: "win", Offset: "1000"}, func(t *testing.T, q pageQuery) {
			if q.Offset != 1000 {
				t.Fatalf("offset %d", q.Offset)
			}
		}},
		{"same day range", ResultsParams{Q: "kube", Type: "win", DateFrom: "2026-01-01", DateTo: "2026-01-01"}, func(t *testing.T, q pageQuery) {
			if q.Filters.DateFrom == nil || !q.Filters.DateFrom.Equal(date("2026-01-01")) || !q.Filters.DateTo.Equal(date("2026-01-01")) {
				t.Fatalf("dates %+v", q.Filters)
			}
		}},
		{"only date_from", ResultsParams{Q: "kube", Type: "win", DateFrom: "2026-01-01"}, func(t *testing.T, q pageQuery) {
			if q.Filters.DateFrom == nil || q.Filters.DateTo != nil {
				t.Fatalf("dates %+v", q.Filters)
			}
		}},
		{"category and tag on wins, newest", ResultsParams{Q: "kube", Type: "win", Category: "cost_saving", Tag: tagID, Sort: "newest"}, func(t *testing.T, q pageQuery) {
			if q.Filters.Category == nil || *q.Filters.Category != "cost_saving" {
				t.Fatalf("category %+v", q.Filters.Category)
			}
			if q.Filters.TagID == nil || q.Filters.TagID.String() != tagID {
				t.Fatalf("tag %+v", q.Filters.TagID)
			}
			if q.Sort != SortNewest {
				t.Fatalf("sort %q", q.Sort)
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fs := newFakeStore()
			if _, err := NewService(fs).Results(context.Background(), testUser, tt.params); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(fs.pages) != 1 {
				t.Fatalf("want one page query, got %v", fs.calls)
			}
			tt.check(t, fs.pages[0])
		})
	}
}

func TestPaletteValidation(t *testing.T) {
	tests := []struct {
		q       string
		wantMsg string
	}{
		{"", "q must be at least 2 characters"},
		{"k", "q must be at least 2 characters"},
		{strings.Repeat("a", 201), "q must be at most 200 characters"},
		{"\xff\xfe", "q must be valid UTF-8"},
		{strings.Repeat("word ", 17), "q can have at most 16 words or phrases"},
	}
	for _, tt := range tests {
		fs := newFakeStore()
		_, err := NewService(fs).Palette(context.Background(), testUser, tt.q)
		var ve *ValidationError
		if !errors.As(err, &ve) || ve.Message != tt.wantMsg {
			t.Fatalf("Palette(%q) error = %v, want %q", tt.q, err, tt.wantMsg)
		}
		if len(fs.calls) != 0 {
			t.Fatalf("store called: %v", fs.calls)
		}
	}
}

func assertGroupsInOrder(t *testing.T, res PaletteResult) {
	t.Helper()
	if len(res.Groups) != len(Order) {
		t.Fatalf("%d groups, want %d", len(res.Groups), len(Order))
	}
	for i, g := range res.Groups {
		if g.Type != Order[i] {
			t.Fatalf("group %d is %q, want %q", i, g.Type, Order[i])
		}
		if g.Items == nil {
			t.Fatalf("group %q has nil items", g.Type)
		}
	}
}

func TestPaletteNotSearchable(t *testing.T) {
	tests := []struct {
		name    string
		q       string
		numNode int
		calls   []string
	}{
		{"punctuation only runs no query", "!!", 1, nil},
		{"single letters only runs no query", "a & b | !c", 1, nil},
		{"emoji only runs no query", "🚀🚀", 1, nil},
		{"stop words only, reported by Postgres", `"the of"`, 0, []string{"palette"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fs := newFakeStore()
			fs.numNode = tt.numNode
			fs.rows[TypeWin] = winRows(2)
			res, err := NewService(fs).Palette(context.Background(), testUser, tt.q)
			if err != nil {
				t.Fatal(err)
			}
			if res.Searchable || res.Total != 0 {
				t.Fatalf("want not searchable with zero total, got %+v", res)
			}
			assertGroupsInOrder(t, res)
			for _, g := range res.Groups {
				if g.Total != 0 || len(g.Items) != 0 {
					t.Fatalf("group %q not empty", g.Type)
				}
			}
			if !reflect.DeepEqual(fs.calls, tt.calls) {
				t.Fatalf("calls = %v, want %v", fs.calls, tt.calls)
			}
		})
	}
}

func TestPaletteGroups(t *testing.T) {
	fs := newFakeStore()
	fs.lexemes = map[string][]string{"migration": {"migrat"}, "kube": {"kube"}}
	wins := winRows(7)
	fs.rows[TypeWin] = wins
	fs.rows[TypeSkill] = skillRows(1)
	fs.rows[TypeTag] = tagRows(1)
	firstWin := wins[0].(winRow).ID
	fs.tags[firstWin] = []TagRef{{ID: uuid.New(), Name: "platform", Colour: "#123456"}}

	res, err := NewService(fs).Palette(context.Background(), testUser, "migration kube")
	if err != nil {
		t.Fatal(err)
	}
	if !res.Searchable || res.Total != 9 {
		t.Fatalf("searchable=%v total=%d, want true and 9", res.Searchable, res.Total)
	}
	assertGroupsInOrder(t, res)

	wantTotals := map[string]int{TypeWin: 7, TypeSkill: 1, TypeTag: 1}
	wantItems := map[string]int{TypeWin: 5, TypeSkill: 1, TypeTag: 1}
	for _, g := range res.Groups {
		if g.Total != wantTotals[g.Type] || len(g.Items) != wantItems[g.Type] {
			t.Fatalf("group %q: total %d items %d", g.Type, g.Total, len(g.Items))
		}
	}

	if !reflect.DeepEqual(fs.words[0], []string{"migration", "kube"}) {
		t.Fatalf("highlight words sent = %v", fs.words[0])
	}
	if got := fs.calls; !reflect.DeepEqual(got, []string{"palette", "wintags"}) {
		t.Fatalf("calls = %v", got)
	}

	win := res.Groups[0].Items[0]
	meta := win.Meta.(WinMeta)
	if len(meta.Tags) != 1 || meta.Tags[0].Name != "platform" {
		t.Fatalf("win tags = %+v", meta.Tags)
	}
	if other := res.Groups[0].Items[1].Meta.(WinMeta); other.Tags == nil {
		t.Fatal("a win with no tags must have an empty tag list, not null")
	}
	if got := markedTexts(win.Title); !reflect.DeepEqual(got, []string{"Kubernetes"}) {
		t.Fatalf("title marks = %v", got)
	}
}

func TestResultsNotSearchable(t *testing.T) {
	tests := []struct {
		name       string
		params     ResultsParams
		numNode    int
		wantType   string
		wantCounts bool
		wantCalls  []string
	}{
		{"punctuation only", ResultsParams{Q: "!!"}, 1, TypeWin, true, nil},
		{"punctuation only keeps the type", ResultsParams{Q: "--", Type: "job"}, 1, TypeJob, true, nil},
		{"punctuation only on a later page", ResultsParams{Q: "!!", Offset: "20"}, 1, TypeWin, false, nil},
		{"stop words with a type", ResultsParams{Q: `"the of"`, Type: "skill"}, 0, TypeSkill, true, []string{"page:skill"}},
		{"stop words without a type", ResultsParams{Q: `"the of"`}, 0, TypeWin, true, []string{"counts"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fs := newFakeStore()
			fs.numNode = tt.numNode
			fs.rows[TypeWin] = winRows(3)
			res, err := NewService(fs).Results(context.Background(), testUser, tt.params)
			if err != nil {
				t.Fatal(err)
			}
			if res.Searchable || res.Total != 0 || len(res.Items) != 0 || res.Items == nil || res.NextOffset != nil {
				t.Fatalf("want an empty unsearchable page, got %+v", res)
			}
			if res.Type != tt.wantType {
				t.Fatalf("type %q, want %q", res.Type, tt.wantType)
			}
			if tt.wantCounts {
				if len(res.Counts) != len(Order) {
					t.Fatalf("counts = %v, want all seven at zero", res.Counts)
				}
				for typ, n := range res.Counts {
					if n != 0 {
						t.Fatalf("count %s = %d", typ, n)
					}
				}
			} else if res.Counts != nil {
				t.Fatalf("counts = %v, want nil", res.Counts)
			}
			if !reflect.DeepEqual(fs.calls, tt.wantCalls) {
				t.Fatalf("calls = %v, want %v", fs.calls, tt.wantCalls)
			}
		})
	}
}

func TestResultsDefaultType(t *testing.T) {
	tests := []struct {
		name      string
		rows      map[string][]hitRow
		params    ResultsParams
		wantType  string
		wantCalls []string
	}{
		{"all zero falls back to win, no page query", nil, ResultsParams{Q: "kube"}, TypeWin, []string{"counts"}},
		{"first non zero in the fixed order",
			map[string][]hitRow{TypeCertification: {certRow{ID: uuid.New(), Name: "CKA", SortDate: date("2026-01-01")}}, TypeTag: tagRows(2)},
			ResultsParams{Q: "kube"}, TypeCertification, []string{"counts", "page:certification"}},
		{"skills hidden by a date filter",
			map[string][]hitRow{TypeSkill: skillRows(3), TypeTag: tagRows(1)},
			ResultsParams{Q: "kube", DateFrom: "2026-01-01"}, TypeWin, []string{"counts"}},
		{"tag chosen when it is the only match", map[string][]hitRow{TypeTag: tagRows(2)},
			ResultsParams{Q: "kube"}, TypeTag, []string{"counts", "page:tag"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fs := newFakeStore()
			for typ, r := range tt.rows {
				fs.rows[typ] = r
			}
			res, err := NewService(fs).Results(context.Background(), testUser, tt.params)
			if err != nil {
				t.Fatal(err)
			}
			if res.Type != tt.wantType {
				t.Fatalf("type %q, want %q", res.Type, tt.wantType)
			}
			if !reflect.DeepEqual(fs.calls, tt.wantCalls) {
				t.Fatalf("calls = %v, want %v", fs.calls, tt.wantCalls)
			}
			if res.Counts == nil {
				t.Fatal("counts must be present on the first page")
			}
			// The page query that follows the counts does not repeat the analysis.
			for _, o := range fs.opts {
				if o.Analyse || o.Counts {
					t.Fatalf("page after counts repeated work: %+v", o)
				}
			}
		})
	}
}

func TestResultsCounts(t *testing.T) {
	tests := []struct {
		name       string
		params     ResultsParams
		wantCounts map[string]int
		wantOpts   pageOptions
		wantCalls  []string
	}{
		{"first page carries counts", ResultsParams{Q: "kube", Type: "win"},
			map[string]int{"win": 3, "job": 0, "certification": 0, "skill": 2, "application": 0, "packet": 0, "tag": 1},
			pageOptions{Analyse: true, Counts: true}, []string{"page:win", "wintags"}},
		{"date filter forces skill and tag to zero", ResultsParams{Q: "kube", Type: "win", DateTo: "2026-12-31"},
			map[string]int{"win": 3, "job": 0, "certification": 0, "skill": 0, "application": 0, "packet": 0, "tag": 0},
			pageOptions{Analyse: true, Counts: true}, []string{"page:win", "wintags"}},
		{"later page has null counts", ResultsParams{Q: "kube", Type: "win", Offset: "2"},
			nil, pageOptions{Analyse: true, Counts: false}, []string{"page:win", "wintags"}},
		{"later page without a type still chooses one", ResultsParams{Q: "kube", Offset: "2"},
			nil, pageOptions{}, []string{"counts", "page:win", "wintags"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fs := newFakeStore()
			fs.rows[TypeWin] = winRows(3)
			fs.rows[TypeSkill] = skillRows(2)
			fs.rows[TypeTag] = tagRows(1)
			res, err := NewService(fs).Results(context.Background(), testUser, tt.params)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(res.Counts, tt.wantCounts) {
				t.Fatalf("counts = %v, want %v", res.Counts, tt.wantCounts)
			}
			if !reflect.DeepEqual(fs.calls, tt.wantCalls) {
				t.Fatalf("calls = %v, want %v", fs.calls, tt.wantCalls)
			}
			last := fs.opts[len(fs.opts)-1]
			last.Words = nil
			if !reflect.DeepEqual(last, tt.wantOpts) {
				t.Fatalf("page options = %+v, want %+v", last, tt.wantOpts)
			}
		})
	}
}

func TestResultsNextOffset(t *testing.T) {
	intp := func(n int) *int { return &n }
	tests := []struct {
		name          string
		total         int
		limit, offset string
		wantItems     int
		wantNext      *int
	}{
		{"more remain", 45, "", "", 20, intp(20)},
		{"second page", 45, "", "20", 20, intp(40)},
		{"last partial page", 45, "", "40", 5, nil},
		{"exact fit", 40, "", "20", 20, nil},
		{"single result", 1, "", "", 1, nil},
		{"offset past the end", 10, "", "20", 0, nil},
		{"limit 1", 3, "1", "1", 1, intp(2)},
		{"next would pass the offset cap", 2000, "50", "960", 50, nil},
		{"next lands on the offset cap", 2000, "50", "950", 50, intp(1000)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fs := newFakeStore()
			fs.rows[TypeWin] = winRows(tt.total)
			res, err := NewService(fs).Results(context.Background(), testUser,
				ResultsParams{Q: "kube", Type: "win", Limit: tt.limit, Offset: tt.offset})
			if err != nil {
				t.Fatal(err)
			}
			if len(res.Items) != tt.wantItems {
				t.Fatalf("items = %d, want %d", len(res.Items), tt.wantItems)
			}
			if res.Total != tt.total && tt.wantItems > 0 {
				t.Fatalf("total = %d, want %d", res.Total, tt.total)
			}
			if !reflect.DeepEqual(res.NextOffset, tt.wantNext) {
				t.Fatalf("next_offset = %s, want %s", fmtIntPtr(res.NextOffset), fmtIntPtr(tt.wantNext))
			}
		})
	}
}

func fmtIntPtr(p *int) string {
	if p == nil {
		return "nil"
	}
	return strconv.Itoa(*p)
}

func TestStoreErrorsPropagate(t *testing.T) {
	for _, sentinel := range []error{context.DeadlineExceeded, context.Canceled, errors.New("boom")} {
		fs := newFakeStore()
		fs.err = sentinel
		svc := NewService(fs)
		if _, err := svc.Palette(context.Background(), testUser, "kube"); !errors.Is(err, sentinel) {
			t.Fatalf("palette: %v does not wrap %v", err, sentinel)
		}
		if _, err := svc.Results(context.Background(), testUser, ResultsParams{Q: "kube", Type: "job"}); !errors.Is(err, sentinel) {
			t.Fatalf("results with type: %v does not wrap %v", err, sentinel)
		}
		if _, err := svc.Results(context.Background(), testUser, ResultsParams{Q: "kube"}); !errors.Is(err, sentinel) {
			t.Fatalf("results without type: %v does not wrap %v", err, sentinel)
		}
	}
}

// TestItemJSON checks the wire shape of every item type against the contract.
func TestItemJSON(t *testing.T) {
	end := date("2023-06-30")
	earned := date("2025-11-02")
	applied := date("2026-02-01")
	role := "Staff Engineer, Acme Ltd"
	long := "Kick off. " + filler(60)

	h := newHighlighter(Parsed{Words: []string{"kubernetes"}, PrefixWord: "kube"},
		map[string][]string{"kubernetes": {"kubernet"}, "kube": {"kube"}})

	tests := []struct {
		name string
		row  hitRow
		// want holds expected top level values after a JSON round trip; meta
		// keys are checked separately.
		wantDate    any
		wantSnippet string // "null", "marked" or "plain"
		wantMeta    []string
	}{
		{"win with a matching description",
			winRow{ID: uuid.New(), Title: "Rollout", Body: strPtr("Moved to Kubernetes in a week"), Category: "shipped_feature", OccurredOn: date("2026-03-14")},
			"2026-03-14", "marked", []string{"category", "tags"}},
		{"win falls back to the start of its description",
			winRow{ID: uuid.New(), Title: "Kubernetes", Body: &long, Category: "general", OccurredOn: date("2026-03-14")},
			"2026-03-14", "plain", []string{"category", "tags"}},
		{"win without a description",
			winRow{ID: uuid.New(), Title: "Kubernetes", Category: "general", OccurredOn: date("2026-03-14")},
			"2026-03-14", "null", []string{"category", "tags"}},
		{"job",
			jobRow{ID: uuid.New(), Title: "Platform engineer", Company: "Kube Ltd", Notes: strPtr("ran kubernetes"), StartDate: date("2021-04-01"), EndDate: &end},
			"2021-04-01", "marked", []string{"company", "end_date", "start_date"}},
		{"job with no snippet match",
			jobRow{ID: uuid.New(), Title: "Kubernetes lead", Company: "Acme", Responsibilities: strPtr("Hiring"), StartDate: date("2021-04-01")},
			"2021-04-01", "null", []string{"company", "end_date", "start_date"}},
		{"certification",
			certRow{ID: uuid.New(), Name: "CKA", Provider: "Linux Foundation", Status: "passed", EarnedDate: &earned, StudyNotes: strPtr("kubectl drills"), SortDate: earned},
			"2025-11-02", "marked", []string{"earned_date", "provider", "status"}},
		{"skill has no date",
			skillRow{ID: uuid.New(), Name: "Kubernetes", Category: strPtr("Infrastructure"), Proficiency: 3},
			nil, "null", []string{"category", "proficiency"}},
		{"application never carries salary",
			applicationRow{ID: uuid.New(), Title: "SRE", Company: "Kube Co", Status: "interview", AppliedDate: &applied, SortDate: applied},
			"2026-02-01", "null", []string{"applied_date", "company", "status"}},
		{"packet",
			packetRow{ID: uuid.New(), Title: "H1 review", RoleLabel: &role, Intro: "Kubernetes migration", PeriodStart: date("2026-01-01"), PeriodEnd: date("2026-06-30")},
			"2026-06-30", "marked", []string{"period_end", "period_start", "role_label"}},
		{"tag",
			tagRow{ID: uuid.New(), Name: "kubernetes", Colour: "#5a7a62", WinCount: 14},
			nil, "null", []string{"colour", "win_count"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			item := tt.row.toItem(h, paletteSnippet)
			if item.Type != tt.row.rowType() {
				t.Fatalf("type %q, want %q", item.Type, tt.row.rowType())
			}
			raw, err := json.Marshal(item)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(strings.ToLower(string(raw)), "salary") {
				t.Fatalf("item JSON mentions salary: %s", raw)
			}
			var m map[string]any
			if err := json.Unmarshal(raw, &m); err != nil {
				t.Fatal(err)
			}
			keys := make([]string, 0, len(m))
			for k := range m {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			if want := []string{"date", "id", "meta", "snippet", "title", "type"}; !reflect.DeepEqual(keys, want) {
				t.Fatalf("keys %v, want %v", keys, want)
			}
			if !reflect.DeepEqual(m["date"], tt.wantDate) {
				t.Fatalf("date = %v, want %v", m["date"], tt.wantDate)
			}
			if _, ok := m["title"].([]any); !ok {
				t.Fatalf("title is not an array: %v", m["title"])
			}
			switch tt.wantSnippet {
			case "null":
				if m["snippet"] != nil {
					t.Fatalf("snippet = %v, want null", m["snippet"])
				}
			case "marked", "plain":
				hasMark := len(markedTexts(item.Snippet)) > 0
				if hasMark != (tt.wantSnippet == "marked") {
					t.Fatalf("snippet marks = %v, want %s: %#v", hasMark, tt.wantSnippet, item.Snippet)
				}
			}
			meta, ok := m["meta"].(map[string]any)
			if !ok {
				t.Fatalf("meta is not an object: %v", m["meta"])
			}
			metaKeys := make([]string, 0, len(meta))
			for k := range meta {
				metaKeys = append(metaKeys, k)
			}
			sort.Strings(metaKeys)
			if !reflect.DeepEqual(metaKeys, tt.wantMeta) {
				t.Fatalf("meta keys %v, want %v", metaKeys, tt.wantMeta)
			}
		})
	}
}

func TestSkillCategoryNullWhenEmpty(t *testing.T) {
	h := newHighlighter(Parsed{PrefixWord: "kube"}, nil)
	for _, c := range []*string{nil, strPtr(""), strPtr("  \n ")} {
		item := skillRow{ID: uuid.New(), Name: "Kubernetes", Category: c, Proficiency: 2}.toItem(h, paletteSnippet)
		if item.Meta.(SkillMeta).Category != nil {
			t.Fatalf("category %v: want nil", c)
		}
	}
}

func TestResultsPageJSON(t *testing.T) {
	fs := newFakeStore()
	fs.rows[TypeWin] = winRows(1)
	res, err := NewService(fs).Results(context.Background(), testUser, ResultsParams{Q: "kube", Offset: "0"})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"searchable", "type", "counts", "total", "items", "offset", "next_offset"} {
		if _, ok := m[k]; !ok {
			t.Fatalf("missing %q in %s", k, raw)
		}
	}
	if m["next_offset"] != nil {
		t.Fatalf("next_offset = %v, want null", m["next_offset"])
	}
	if strings.Contains(string(raw), "kube\"") {
		t.Fatalf("response echoes the query: %s", raw)
	}
}
