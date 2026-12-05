package search

import (
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

func TestParseQuery(t *testing.T) {
	sixteen := make([]string, 16)
	for i := range sixteen {
		sixteen[i] = fmt.Sprintf("w%02d", i+1)
	}
	seventeen := append(append([]string{}, sixteen...), "w17")

	tests := []struct {
		name    string
		in      string
		want    Parsed
		wantErr error
	}{
		// Length and encoding.
		{name: "empty", in: "", wantErr: ErrTooShort},
		{name: "one rune", in: "k", wantErr: ErrTooShort},
		{name: "whitespace only", in: "    ", wantErr: ErrTooShort},
		{name: "tabs and newlines only", in: "\t\n\r\n", wantErr: ErrTooShort},
		{name: "one rune after trimming", in: "  k \n", wantErr: ErrTooShort},
		{name: "one rune padded by control characters", in: "\x00k\x01", wantErr: ErrTooShort},
		{name: "200 runes accepted", in: strings.Repeat("a", 200),
			want: Parsed{Prefix: "'" + strings.Repeat("a", 200) + "':*", PrefixWord: strings.Repeat("a", 200)}},
		{name: "200 runes with padding accepted", in: "  " + strings.Repeat("é", 200) + "  ",
			want: Parsed{Prefix: "'" + strings.Repeat("é", 200) + "':*", PrefixWord: strings.Repeat("é", 200)}},
		{name: "201 runes rejected", in: strings.Repeat("a", 201), wantErr: ErrTooLong},
		{name: "201 multi byte runes rejected", in: strings.Repeat("日", 201), wantErr: ErrTooLong},
		{name: "invalid UTF-8", in: "ab\xffcd", wantErr: ErrInvalidEncoding},
		{name: "truncated multi byte sequence", in: "caf\xc3", wantErr: ErrInvalidEncoding},

		// The behaviour table in the contract, section 2.3.
		{name: "single prefix word", in: "kube",
			want: Parsed{Prefix: "'kube':*", PrefixWord: "kube"}},
		{name: "complete word and prefix", in: "migration kube",
			want: Parsed{Full: "'migration'", Prefix: "'kube':*", Words: []string{"migration"}, PrefixWord: "kube"}},
		{name: "closed phrase", in: `"cost saving"`,
			want: Parsed{Full: "'cost saving'", Words: []string{"cost", "saving"}}},
		{name: "unpaired quote is ignored", in: `"cost sav`,
			want: Parsed{Full: "'cost'", Prefix: "'sav':*", Words: []string{"cost"}, PrefixWord: "sav"}},
		{name: "word phrase and prefix", in: `migration "board meeting" q3`,
			want: Parsed{Full: "'migration' & 'board meeting'", Prefix: "'q3':*",
				Words: []string{"migration", "board", "meeting"}, PrefixWord: "q3"}},
		{name: "operators and single letters only", in: `a & b | !c`, want: Parsed{}},
		{name: "tsquery operators stripped", in: `foo:* & bar`,
			want: Parsed{Full: "'foo'", Prefix: "'bar':*", Words: []string{"foo"}, PrefixWord: "bar"}},
		{name: "SQL injection attempt", in: `'; DROP TABLE wins; --`,
			want: Parsed{Full: "'DROP' & 'TABLE'", Prefix: "'wins':*", Words: []string{"drop", "table"}, PrefixWord: "wins"}},
		{name: "host like token", in: "node.js",
			want: Parsed{Prefix: "'node.js':*", PrefixWord: "js"}},
		{name: "hyphenated word", in: "cost-saving",
			want: Parsed{Prefix: "'cost-saving':*", PrefixWord: "saving"}},
		{name: "precomposed accent", in: "café",
			want: Parsed{Prefix: "'café':*", PrefixWord: "café"}},
		{name: "combining mark kept", in: "nai\u0308ve",
			want: Parsed{Prefix: "'nai\u0308ve':*", PrefixWord: "nai\u0308ve"}},
		{name: "CJK run", in: "日本語",
			want: Parsed{Prefix: "'日本語':*", PrefixWord: "日本語"}},
		{name: "emoji removed", in: "🚀 launch",
			want: Parsed{Prefix: "'launch':*", PrefixWord: "launch"}},
		{name: "stop word as prefix", in: "the",
			want: Parsed{Prefix: "'the':*", PrefixWord: "the"}},
		{name: "stop word phrase", in: `"the of"`,
			want: Parsed{Full: "'the of'", Words: []string{"the", "of"}}},
		{name: "16 operands", in: strings.Join(sixteen, " "),
			want: Parsed{
				Full:       "'" + strings.Join(sixteen[:15], "' & '") + "'",
				Prefix:     "'w16':*",
				Words:      sixteen[:15],
				PrefixWord: "w16",
			}},
		{name: "17 operands", in: strings.Join(seventeen, " "), wantErr: ErrTooManyTerms},
		{name: "17 operands counting phrases", in: strings.Join(sixteen, " ") + ` "board meeting"`, wantErr: ErrTooManyTerms},

		// Control and format characters.
		{name: "NUL becomes a separator", in: "ab\x00cd",
			want: Parsed{Full: "'ab'", Prefix: "'cd':*", Words: []string{"ab"}, PrefixWord: "cd"}},
		{name: "C1 control character", in: "ab\u0085cd",
			want: Parsed{Full: "'ab'", Prefix: "'cd':*", Words: []string{"ab"}, PrefixWord: "cd"}},
		{name: "zero width joiner", in: "ab\u200dcd",
			want: Parsed{Full: "'ab'", Prefix: "'cd':*", Words: []string{"ab"}, PrefixWord: "cd"}},
		{name: "byte order mark", in: "\ufeffkube",
			want: Parsed{Prefix: "'kube':*", PrefixWord: "kube"}},
		{name: "tabs and newlines between words", in: "led\tthe\nmigration",
			want: Parsed{Full: "'led' & 'the'", Prefix: "'migration':*", Words: []string{"led", "the"}, PrefixWord: "migration"}},

		// Quotes.
		{name: "smart quotes", in: "\u201ccost saving\u201d",
			want: Parsed{Full: "'cost saving'", Words: []string{"cost", "saving"}}},
		{name: "low and double prime quotes", in: "\u201ecost saving\u2033",
			want: Parsed{Full: "'cost saving'", Words: []string{"cost", "saving"}}},
		{name: "two adjacent phrases", in: `"a b""c d"`,
			want: Parsed{Full: "'a b' & 'c d'"}},
		{name: "empty phrase alone", in: `""`, want: Parsed{}},
		{name: "empty phrase after a word", in: `foo ""`,
			want: Parsed{Prefix: "'foo':*", PrefixWord: "foo"}},
		{name: "phrase of one letter", in: `"a"`, want: Parsed{}},
		{name: "phrase of one word is complete, not prefix", in: `"kube"`,
			want: Parsed{Full: "'kube'", Words: []string{"kube"}}},
		{name: "punctuation after a closing phrase", in: `foo "bar baz" !!`,
			want: Parsed{Full: "'foo' & 'bar baz'", Words: []string{"foo", "bar", "baz"}}},
		{name: "phrase inner whitespace collapsed", in: "\"board   \t meeting\"",
			want: Parsed{Full: "'board meeting'", Words: []string{"board", "meeting"}}},
		{name: "single quote inside a phrase", in: `"it's done"`,
			want: Parsed{Full: "'it s done'", Words: []string{"it", "done"}}},
		{name: "three quotes", in: `"ab cd" "ef gh`,
			want: Parsed{Full: "'ab cd' & 'ef'", Prefix: "'gh':*", Words: []string{"ab", "cd", "ef"}, PrefixWord: "gh"}},
		{name: "unpaired quote leaves single letters as bare chunks", in: `"a b" "c d`,
			want: Parsed{Full: "'a b'"}},

		// Sanitising.
		{name: "punctuation only", in: "!!", want: Parsed{}},
		{name: "joiners only", in: ".-_", want: Parsed{}},
		{name: "double dash", in: "--", want: Parsed{}},
		{name: "leading and trailing joiners trimmed", in: "-foo. /bar@",
			want: Parsed{Full: "'foo'", Prefix: "'bar':*", Words: []string{"foo"}, PrefixWord: "bar"}},
		{name: "two emoji pass length but are not searchable", in: "🚀🚀", want: Parsed{}},
		{name: "backslash", in: `foo\bar`,
			want: Parsed{Full: "'foo'", Prefix: "'bar':*", Words: []string{"foo"}, PrefixWord: "bar"}},
		{name: "backslash quote escape attempt", in: `ab\'cd`,
			want: Parsed{Full: "'ab'", Prefix: "'cd':*", Words: []string{"ab"}, PrefixWord: "cd"}},
		{name: "parentheses and angle brackets", in: "(foo <-> bar)",
			want: Parsed{Full: "'foo'", Prefix: "'bar':*", Words: []string{"foo"}, PrefixWord: "bar"}},
		{name: "superscript digits are not digits", in: "x² y³", want: Parsed{}},
		{name: "one letter prefix chunk keeps no highlight word", in: "ab.c",
			want: Parsed{Prefix: "'ab.c':*"}},

		// Case and deduplication.
		{name: "mixed case lowered for highlighting only", in: "Kubernetes Migration",
			want: Parsed{Full: "'Kubernetes'", Prefix: "'Migration':*", Words: []string{"kubernetes"}, PrefixWord: "migration"}},
		{name: "duplicate words", in: "Cost cost COST saving",
			want: Parsed{Full: "'Cost' & 'cost' & 'COST'", Prefix: "'saving':*", Words: []string{"cost"}, PrefixWord: "saving"}},
		{name: "upper case non ASCII", in: "ÄRGER über",
			want: Parsed{Full: "'ÄRGER'", Prefix: "'über':*", Words: []string{"ärger"}, PrefixWord: "über"}},
		{name: "trailing space still prefix", in: "kube ",
			want: Parsed{Prefix: "'kube':*", PrefixWord: "kube"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseQuery(tt.in)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, want %v", err, tt.wantErr)
			}
			if tt.wantErr != nil {
				return
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("ParseQuery(%q)\n got  %#v\n want %#v", tt.in, got, tt.want)
			}
			assertSafeOperands(t, got)
		})
	}
}

var (
	fullOperand   = regexp.MustCompile(`^'[^'\\]+'$`)
	prefixOperand = regexp.MustCompile(`^'[^'\\]+':\*$`)
)

// assertSafeOperands checks the property that makes the tsquery text safe:
// every operand is single quoted and contains no quote or backslash.
func assertSafeOperands(t *testing.T, p Parsed) {
	t.Helper()
	if p.Full != "" {
		for _, op := range strings.Split(p.Full, " & ") {
			if !fullOperand.MatchString(op) {
				t.Fatalf("unsafe Full operand %q in %q", op, p.Full)
			}
		}
	}
	if p.Prefix != "" && !prefixOperand.MatchString(p.Prefix) {
		t.Fatalf("unsafe Prefix %q", p.Prefix)
	}
	if p.Searchable() != (p.Full != "" || p.Prefix != "") {
		t.Fatal("Searchable disagrees with Full and Prefix")
	}
}

func TestHighlightWords(t *testing.T) {
	tests := []struct {
		name string
		p    Parsed
		want []string
	}{
		{"none", Parsed{}, []string{}},
		{"words only", Parsed{Words: []string{"a1", "b2"}}, []string{"a1", "b2"}},
		{"prefix only", Parsed{PrefixWord: "kube"}, []string{"kube"}},
		{"prefix duplicates a word", Parsed{Words: []string{"kube"}, PrefixWord: "kube"}, []string{"kube"}},
		{"both", Parsed{Words: []string{"migration"}, PrefixWord: "kube"}, []string{"migration", "kube"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.p.HighlightWords(); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("got %#v, want %#v", got, tt.want)
			}
		})
	}
}

// FuzzParseQuery checks the safety properties for arbitrary input: no panic,
// operands always quoted with no quote or backslash inside, at most 16 of
// them, and lower cased highlight words.
func FuzzParseQuery(f *testing.F) {
	for _, s := range []string{"kube", `"cost sav`, `'; DROP TABLE wins; --`, `a\'b`, "日本語 🚀", `"a""b"`, "x:*&y|!z"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, in string) {
		p, err := ParseQuery(in)
		if err != nil {
			return
		}
		assertSafeOperands(t, p)
		n := 0
		if p.Full != "" {
			n += len(strings.Split(p.Full, " & "))
		}
		if p.Prefix != "" {
			n++
		}
		if n > maxOperands {
			t.Fatalf("%d operands", n)
		}
		for _, w := range append(append([]string{}, p.Words...), p.PrefixWord) {
			if w != strings.ToLower(w) {
				t.Fatalf("highlight word %q is not lower cased", w)
			}
		}
	})
}
