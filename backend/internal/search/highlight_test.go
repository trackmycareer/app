package search

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"
)

func hl(words []string, prefix string, lex map[string][]string) highlighter {
	return newHighlighter(Parsed{Words: words, PrefixWord: prefix}, lex)
}

func joinSegments(segs []Segment) string {
	var b strings.Builder
	for _, s := range segs {
		b.WriteString(s.Text)
	}
	return b.String()
}

func markedTexts(segs []Segment) []string {
	var out []string
	for _, s := range segs {
		if s.Match {
			out = append(out, s.Text)
		}
	}
	return out
}

// checkSegments asserts the segment invariants from the contract: never nil,
// no empty text, no two neighbours with the same flag, valid UTF-8.
func checkSegments(t *testing.T, segs []Segment) {
	t.Helper()
	if segs == nil {
		t.Fatal("segments are nil")
	}
	for i, s := range segs {
		if s.Text == "" {
			t.Fatalf("segment %d is empty: %#v", i, segs)
		}
		if !utf8.ValidString(s.Text) {
			t.Fatalf("segment %d is not valid UTF-8", i)
		}
		if i > 0 && segs[i-1].Match == s.Match {
			t.Fatalf("segments %d and %d share match=%v: %#v", i-1, i, s.Match, segs)
		}
	}
}

// filler returns n distinct five rune words separated by spaces.
func filler(n int) string {
	w := make([]string, n)
	for i := range w {
		w[i] = fmt.Sprintf("w%04d", i)
	}
	return strings.Join(w, " ")
}

func TestSegments(t *testing.T) {
	migration := map[string][]string{"migration": {"migrat"}}

	tests := []struct {
		name        string
		h           highlighter
		text        string
		wantDisplay string
		wantMarked  []string
	}{
		{"stems mark inflections", hl([]string{"migration"}, "", migration),
			"Migrated twice, migrating now, migration done",
			"Migrated twice, migrating now, migration done",
			[]string{"Migrated", "migrating", "migration"}},
		{"stem prefix within 4 extra runes", hl([]string{"migration"}, "", migration),
			"migrations migrationally", "migrations migrationally", []string{"migrations"}},
		{"documented over highlight of a shared stem prefix", hl([]string{"migration"}, "", migration),
			"migratory birds", "migratory birds", []string{"migratory"}},
		{"y to i rule", hl([]string{"happiness"}, "", map[string][]string{"happiness": {"happi"}}),
			"A happy team", "A happy team", []string{"happy"}},
		{"prefix marks the whole word", hl(nil, "kube", map[string][]string{"kube": {"kube"}}),
			"Ran Kubernetes and kubectl, not cube", "Ran Kubernetes and kubectl, not cube",
			[]string{"Kubernetes", "kubectl"}},
		{"prefix through its lexeme", hl(nil, "studies", map[string][]string{"studies": {"studi"}}),
			"Studies done; studied more; studying", "Studies done; studied more; studying",
			[]string{"Studies", "studied"}},
		{"case folding beyond ASCII", hl([]string{"ärger"}, "", map[string][]string{"ärger": {"ärger"}}),
			"ÄRGER und Ärger und ärger", "ÄRGER und Ärger und ärger", []string{"ÄRGER", "Ärger", "ärger"}},
		{"stop word with empty lexemes is not marked",
			hl([]string{"the", "migration"}, "", map[string][]string{"the": {}, "migration": {"migrat"}}),
			"the migration", "the migration", []string{"migration"}},
		{"stop word prefix is still marked", hl(nil, "the", map[string][]string{"the": {}}),
			"the theatre", "the theatre", []string{"the", "theatre"}},
		{"one rune words never marked", hl([]string{"a", "ab"}, "", nil),
			"a b ab", "a b ab", []string{"ab"}},
		{"unknown lexemes match the exact word only", hl([]string{"cost"}, "", nil),
			"cost costs", "cost costs", []string{"cost"}},
		{"newlines and tabs collapsed", hl([]string{"migration"}, "", migration),
			"Led\n\n the\tmigration\r\n", "Led the migration", []string{"migration"}},
		{"control and format characters become spaces", hl([]string{"migration"}, "", migration),
			"Led\x00the\u200bmigration", "Led the migration", []string{"migration"}},
		{"match is the whole text", hl([]string{"migration"}, "", migration),
			"migration", "migration", []string{"migration"}},
		{"phrase words marked one by one",
			hl([]string{"board", "meeting"}, "", map[string][]string{"board": {"board"}, "meeting": {"meet"}}),
			"meeting the board", "meeting the board", []string{"meeting", "board"}},
		{"CJK run matched whole by prefix", hl(nil, "日本", nil),
			"資料 日本語の資料", "資料 日本語の資料", []string{"日本語の資料"}},
		{"digits", hl([]string{"q3"}, "", map[string][]string{"q3": {"q3"}}),
			"Q3 planning", "Q3 planning", []string{"Q3"}},
		{"combining mark inside a word", hl([]string{"nai\u0308ve"}, "", nil),
			"Nai\u0308ve approach", "Nai\u0308ve approach", []string{"Nai\u0308ve"}},
		{"host token parts", hl(nil, "js", nil),
			"Wrote node.js tooling", "Wrote node.js tooling", []string{"js"}},
		{"no match", hl([]string{"migration"}, "", migration),
			"Nothing here", "Nothing here", nil},
		{"empty text", hl([]string{"migration"}, "", migration), "", "", nil},
		{"whitespace only text", hl([]string{"migration"}, "", migration), " \n\t ", "", nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			segs := tt.h.Segments(tt.text)
			checkSegments(t, segs)
			if got := joinSegments(segs); got != tt.wantDisplay {
				t.Fatalf("display = %q, want %q", got, tt.wantDisplay)
			}
			if got := markedTexts(segs); !reflect.DeepEqual(got, tt.wantMarked) {
				t.Fatalf("marked = %#v, want %#v", got, tt.wantMarked)
			}
		})
	}
}

func TestSegmentsExactShape(t *testing.T) {
	h := hl([]string{"migration"}, "", map[string][]string{"migration": {"migrat"}})
	got := h.Segments("Led the migration to Postgres 16")
	want := []Segment{
		{Text: "Led the ", Match: false},
		{Text: "migration", Match: true},
		{Text: " to Postgres 16", Match: false},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

// checkSnippet asserts everything the contract says about a snippet: the
// segment invariants, the window length, ellipses exactly where the text was
// cut, no spaces next to an ellipsis, and no cut inside a grapheme.
func checkSnippet(t *testing.T, src string, segs []Segment, size snippetSize) string {
	t.Helper()
	checkSegments(t, segs)
	display := joinSegments(segs)
	body := display
	lead := strings.HasPrefix(body, ellipsisLead)
	body = strings.TrimPrefix(body, ellipsisLead)
	tail := strings.HasSuffix(body, ellipsisTail)
	body = strings.TrimSuffix(body, ellipsisTail)

	if body == "" {
		t.Fatalf("empty snippet body in %q", display)
	}
	if body != strings.TrimSpace(body) {
		t.Fatalf("spaces next to an ellipsis in %q", display)
	}
	if n := utf8.RuneCountInString(body); n > size.length {
		t.Fatalf("body is %d runes, window is %d", n, size.length)
	}

	norm := string(normalise(src))
	idx := strings.Index(norm, body)
	if idx < 0 {
		t.Fatalf("body %q is not part of the normalised source", body)
	}
	if lead != (idx > 0) {
		t.Fatalf("lead ellipsis = %v, but body starts at byte %d", lead, idx)
	}
	if end := idx + len(body); tail != (end < len(norm)) {
		t.Fatalf("tail ellipsis = %v, but body ends at byte %d of %d", tail, end, len(norm))
	}

	r := []rune(norm)
	start := utf8.RuneCountInString(norm[:idx])
	end := start + utf8.RuneCountInString(body)
	if start > 0 && (extendsGrapheme(r[start]) || r[start-1] == zwj) {
		t.Fatalf("start cut at rune %d splits a grapheme", start)
	}
	if end < len(r) && (extendsGrapheme(r[end]) || r[end-1] == zwj) {
		t.Fatalf("end cut at rune %d splits a grapheme", end)
	}
	return body
}

func TestSnippet(t *testing.T) {
	migration := hl([]string{"migration"}, "", map[string][]string{"migration": {"migrat"}})
	kube := hl(nil, "kube", nil)

	tests := []struct {
		name string
		h    highlighter
		text string
		size snippetSize
		// wantLead and wantTail are the expected ellipses.
		wantLead, wantTail bool
		wantMarked         []string
		// wordBoundaries asserts both cuts landed on spaces.
		wordBoundaries bool
	}{
		{name: "short text, match at 0", h: migration, text: "migration done", size: paletteSnippet,
			wantMarked: []string{"migration"}},
		{name: "long text, match at 0", h: migration, text: "migration " + filler(60), size: paletteSnippet,
			wantTail: true, wantMarked: []string{"migration"}, wordBoundaries: true},
		{name: "long text, match at the end", h: migration, text: filler(60) + " migration", size: paletteSnippet,
			wantLead: true, wantMarked: []string{"migration"}, wordBoundaries: true},
		{name: "match far beyond the window", h: migration, text: filler(100) + " migration " + filler(100),
			size: paletteSnippet, wantLead: true, wantTail: true, wantMarked: []string{"migration"}, wordBoundaries: true},
		{name: "results length", h: migration, text: filler(100) + " migration " + filler(100),
			size: resultsSnippet, wantLead: true, wantTail: true, wantMarked: []string{"migration"}, wordBoundaries: true},
		{name: "two matches in the window", h: migration,
			text: filler(40) + " migration then migrated again " + filler(40), size: paletteSnippet,
			wantLead: true, wantTail: true, wantMarked: []string{"migration", "migrated"}, wordBoundaries: true},
		{name: "newlines collapsed", h: migration, text: "Line one\n\nmigration\n\tline three", size: paletteSnippet,
			wantMarked: []string{"migration"}},
		{name: "word longer than the window", h: kube,
			text: filler(20) + " kube" + strings.Repeat("x", 300) + " " + filler(20), size: paletteSnippet,
			wantLead: true, wantTail: true, wantMarked: []string{"kube" + strings.Repeat("x", 116)}},
		{name: "long word after the lead in", h: kube,
			text: filler(20) + " kube" + strings.Repeat("x", 100) + " " + filler(20), size: paletteSnippet,
			wantLead: true, wantTail: true, wantMarked: []string{"kube" + strings.Repeat("x", 100)}},
		{name: "3 byte runes, no spaces", h: kube,
			text: strings.Repeat("日", 200) + " kube " + strings.Repeat("語", 200), size: paletteSnippet,
			wantLead: true, wantTail: true, wantMarked: []string{"kube"}},
		{name: "4 byte runes, no spaces", h: kube,
			text: strings.Repeat("𝒜", 200) + " kube " + strings.Repeat("🚀", 200), size: paletteSnippet,
			wantLead: true, wantTail: true, wantMarked: []string{"kube"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			segs, ok := tt.h.Snippet(tt.text, tt.size)
			if !ok {
				t.Fatal("expected a snippet")
			}
			body := checkSnippet(t, tt.text, segs, tt.size)
			display := joinSegments(segs)
			if got := strings.HasPrefix(display, ellipsisLead); got != tt.wantLead {
				t.Fatalf("lead ellipsis = %v, want %v: %q", got, tt.wantLead, display)
			}
			if got := strings.HasSuffix(display, ellipsisTail); got != tt.wantTail {
				t.Fatalf("tail ellipsis = %v, want %v: %q", got, tt.wantTail, display)
			}
			if got := markedTexts(segs); !reflect.DeepEqual(got, tt.wantMarked) {
				t.Fatalf("marked = %#v, want %#v", got, tt.wantMarked)
			}
			if tt.wordBoundaries {
				norm := string(normalise(tt.text))
				idx := strings.Index(norm, body)
				if idx > 0 && norm[idx-1] != ' ' {
					t.Fatalf("start cut inside a word: %q", display)
				}
				if end := idx + len(body); end < len(norm) && norm[end] != ' ' {
					t.Fatalf("end cut inside a word: %q", display)
				}
			}
			if tt.size == paletteSnippet && tt.wantLead && len(tt.wantMarked) > 0 {
				// The first mark sits within the lead in.
				lead := strings.Index(body, tt.wantMarked[0])
				if n := utf8.RuneCountInString(body[:lead]); n > tt.size.leadIn {
					t.Fatalf("first mark at rune %d, lead in is %d", n, tt.size.leadIn)
				}
			}
		})
	}
}

func TestSnippetNoMatch(t *testing.T) {
	h := hl([]string{"migration"}, "", map[string][]string{"migration": {"migrat"}})
	for _, text := range []string{"", "   \n\t", "nothing relevant here", filler(100)} {
		if segs, ok := h.Snippet(text, paletteSnippet); ok || segs != nil {
			t.Fatalf("Snippet(%q) = %#v, %v; want nil, false", text, segs, ok)
		}
	}
}

// Hard cuts must never split a combining sequence or an emoji ZWJ sequence.
// Every padding shifts the cut point by one rune, so every split position is
// exercised.
func TestSnippetGraphemeSafeCuts(t *testing.T) {
	kube := hl(nil, "kube", nil)
	family := "👨\u200d👩\u200d👧" // 5 runes
	clusters := map[string]string{
		"combining mark":    "e\u0301",
		"two marks":         "a\u0301\u0323",
		"emoji ZWJ":         family,
		"variation":         "❤\ufe0f",
		"skin tone":         "👍\U0001f3fd",
		"keycap":            "1\ufe0f\u20e3",
		"three byte":        "日",
		"four byte":         "𝒜",
		"flag of two runes": "🇬🇧",
	}
	for name, cluster := range clusters {
		for pad := 0; pad < 6; pad++ {
			padding := strings.Repeat("p", pad)
			end := "kube " + padding + strings.Repeat(cluster, 160)
			start := padding + strings.Repeat(cluster, 160) + " kube"
			for label, text := range map[string]string{"end cut": end, "start cut": start} {
				t.Run(fmt.Sprintf("%s %s pad %d", name, label, pad), func(t *testing.T) {
					for _, size := range []snippetSize{paletteSnippet, resultsSnippet} {
						segs, ok := kube.Snippet(text, size)
						if !ok {
							t.Fatal("expected a snippet")
						}
						checkSnippet(t, text, segs, size)
					}
				})
			}
		}
	}
}

func TestLeadSnippet(t *testing.T) {
	tests := []struct {
		name     string
		text     string
		wantNil  bool
		wantText string
		wantTail bool
	}{
		{name: "empty", text: "", wantNil: true},
		{name: "whitespace", text: " \n ", wantNil: true},
		{name: "short", text: "Shipped the thing.\nIt worked.", wantText: "Shipped the thing. It worked."},
		{name: "long is cut at a space", text: filler(60), wantTail: true},
		{name: "long without spaces is hard cut", text: strings.Repeat("e\u0301", 100), wantTail: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			segs := leadSnippet(tt.text, paletteSnippet)
			if tt.wantNil {
				if segs != nil {
					t.Fatalf("want nil, got %#v", segs)
				}
				return
			}
			checkSnippet(t, tt.text, segs, paletteSnippet)
			if m := markedTexts(segs); m != nil {
				t.Fatalf("lead snippet has marks: %#v", m)
			}
			display := joinSegments(segs)
			if strings.HasPrefix(display, ellipsisLead) {
				t.Fatalf("lead snippet starts with an ellipsis: %q", display)
			}
			if tt.wantText != "" && display != tt.wantText {
				t.Fatalf("display = %q, want %q", display, tt.wantText)
			}
			if got := strings.HasSuffix(display, ellipsisTail); got != tt.wantTail {
				t.Fatalf("tail = %v, want %v", got, tt.wantTail)
			}
		})
	}
}

func TestSafeCut(t *testing.T) {
	r := []rune("ab\u0301c👨\u200d👩d")
	// a b ◌\u0301 c 👨 ZWJ 👩 d
	tests := []struct {
		in, want int
	}{
		{0, 0},
		{1, 1},           // between a and b
		{2, 1},           // before the combining mark: back to before b
		{3, 3},           // between the mark and c
		{5, 4},           // before the ZWJ: back to before the man
		{6, 4},           // after the ZWJ: back to before the man
		{7, 7},           // between woman and d
		{len(r), len(r)}, // at the end
	}
	for _, tt := range tests {
		if got := safeCut(r, tt.in); got != tt.want {
			t.Errorf("safeCut(%d) = %d, want %d", tt.in, got, tt.want)
		}
	}
}

func TestSegmentsBuilder(t *testing.T) {
	r := []rune("ab cd ef")
	tests := []struct {
		name  string
		marks []span
		want  []Segment
	}{
		{"no marks", nil, []Segment{{"ab cd ef", false}}},
		{"mark at start", []span{{0, 2}}, []Segment{{"ab", true}, {" cd ef", false}}},
		{"mark at end", []span{{6, 8}}, []Segment{{"ab cd ", false}, {"ef", true}}},
		{"touching marks merge", []span{{0, 2}, {2, 5}}, []Segment{{"ab cd", true}, {" ef", false}}},
		{"overlapping mark skipped", []span{{0, 4}, {3, 5}}, []Segment{{"ab c", true}, {"d ef", false}}},
		{"whole text", []span{{0, 8}}, []Segment{{"ab cd ef", true}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := segments(r, tt.marks)
			checkSegments(t, got)
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("got %#v, want %#v", got, tt.want)
			}
			if joinSegments(got) != string(r) {
				t.Fatal("segments do not join to the text")
			}
		})
	}
	if got := segments(nil, nil); got == nil || len(got) != 0 {
		t.Fatalf("empty input: got %#v, want an empty non nil slice", got)
	}
}

// FuzzHighlight checks that arbitrary stored text and queries never panic the
// highlighter and always keep the segment invariants: no empty or merged
// neighbours, valid UTF-8, and Segments joining to the normalised text.
func FuzzHighlight(f *testing.F) {
	for _, s := range [][2]string{
		{"Led the migration to Postgres", "migration post"},
		{"e\u0301\u200d\U0001F469\u200d\U0001F4BB caf\u00e9", "caf"},
		{"\u0130stanbul \u0130I", "i\u0307s"},
		{strings.Repeat("x", 400), "xx"},
	} {
		f.Add(s[0], s[1])
	}
	f.Fuzz(func(t *testing.T, text, q string) {
		p, err := ParseQuery(q)
		if err != nil {
			return
		}
		h := newHighlighter(p, nil)
		segs := h.Segments(text)
		checkSegments(t, segs)
		if got, want := joinSegments(segs), string(normalise(text)); got != want {
			t.Fatalf("segments join to %q, want %q", got, want)
		}
		for _, size := range []snippetSize{paletteSnippet, resultsSnippet} {
			if snip, ok := h.Snippet(text, size); ok {
				checkSegments(t, snip)
			}
			if lead := leadSnippet(text, size); lead != nil {
				checkSegments(t, lead)
			}
		}
	})
}
