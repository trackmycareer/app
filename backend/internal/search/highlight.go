package search

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// snippetSize is the window length and lead in, both in runes.
type snippetSize struct {
	length int
	leadIn int
}

var (
	paletteSnippet = snippetSize{length: 120, leadIn: 30}
	resultsSnippet = snippetSize{length: 280, leadIn: 60}
)

// spaceSlack is how far a cut point may move to land on a space.
const spaceSlack = 20

const (
	zwj          = '\u200d'
	ellipsisLead = "… "
	ellipsisTail = " …"
)

// span is a half open range of rune indexes.
type span struct{ start, end int }

// highlighter decides which words in a text to mark. Postgres has already
// decided that the row matches; this only approximates which words caused it,
// because Go has no Snowball stemmer. The contract (section 4.2) lists where
// the two differ.
type highlighter struct {
	words         map[string][]string // complete word to its english lexemes
	prefix        string
	prefixLexemes []string
}

// newHighlighter combines the parsed words with the english lexemes Postgres
// returned for them. A complete word that Postgres reported with no lexemes is
// a stop word: Postgres ignored it when matching, so it is not marked either.
// The prefix word is always kept, because Postgres prefix matches it through
// the simple configuration even when it is a stop word.
func newHighlighter(p Parsed, lexemes map[string][]string) highlighter {
	h := highlighter{words: make(map[string][]string, len(p.Words)), prefix: p.PrefixWord}
	for _, w := range p.Words {
		lex, known := lexemes[w]
		if known && len(lex) == 0 {
			continue
		}
		h.words[w] = lex
	}
	if p.PrefixWord != "" {
		h.prefixLexemes = lexemes[p.PrefixWord]
	}
	return h
}

func runeLen(s string) int { return utf8.RuneCountInString(s) }

// matches reports whether a lower cased word run should be marked.
func (h highlighter) matches(w string) bool {
	if runeLen(w) < 2 {
		return false
	}
	for t, stems := range h.words {
		if w == t {
			return true
		}
		for _, s := range stems {
			if s == "" {
				continue
			}
			if w == s {
				return true
			}
			n := runeLen(s)
			if n >= 4 && strings.HasPrefix(w, s) && runeLen(w)-n <= 4 {
				return true
			}
			// Snowball turns a final y into i ("happy" to "happi").
			if n >= 3 && strings.HasSuffix(s, "i") && strings.HasPrefix(w, strings.TrimSuffix(s, "i")+"y") {
				return true
			}
		}
	}
	if h.prefix != "" {
		if strings.HasPrefix(w, h.prefix) {
			return true
		}
		for _, ps := range h.prefixLexemes {
			if runeLen(ps) >= 2 && strings.HasPrefix(w, ps) {
				return true
			}
		}
	}
	return false
}

// marks returns the spans of every matching word run in r, in order.
func (h highlighter) marks(r []rune) []span {
	var out []span
	for i := 0; i < len(r); {
		if !isWordRune(r[i]) {
			i++
			continue
		}
		j := i
		for j < len(r) && isWordRune(r[j]) {
			j++
		}
		if h.matches(strings.ToLower(string(r[i:j]))) {
			out = append(out, span{i, j})
		}
		i = j
	}
	return out
}

// Segments normalises text and marks every matching word. It never cuts.
func (h highlighter) Segments(text string) []Segment {
	r := normalise(text)
	return segments(r, h.marks(r))
}

// Snippet returns a window of text around its first marked word, with every
// marked word in the window marked. It returns false when nothing is marked.
func (h highlighter) Snippet(text string, size snippetSize) ([]Segment, bool) {
	r := normalise(text)
	m := h.marks(r)
	if len(m) == 0 {
		return nil, false
	}
	start, end := window(r, m[0], size)
	return cutSegments(r, m, start, end), true
}

// leadSnippet is the unmarked start of a text, cut by the same rules, or nil
// when the text is empty. Wins use it when nothing in the description is
// marked.
func leadSnippet(text string, size snippetSize) []Segment {
	r := normalise(text)
	if len(r) == 0 {
		return nil
	}
	end := cutEnd(r, 0, min(len(r), size.length), 0)
	return cutSegments(r, nil, 0, end)
}

// normalise turns control and format characters into spaces, collapses every
// run of whitespace into one space and trims the ends.
func normalise(s string) []rune {
	out := make([]rune, 0, len(s))
	pending := false
	for _, c := range s {
		if isControlOrFormat(c) || unicode.IsSpace(c) {
			pending = true
			continue
		}
		if pending && len(out) > 0 {
			out = append(out, ' ')
		}
		pending = false
		out = append(out, c)
	}
	return out
}

// window picks [start, end) around the first marked span.
func window(r []rune, first span, size snippetSize) (int, int) {
	start := 0
	if first.end-first.start > size.length {
		// The word alone is longer than the window (a long URL, say).
		start = first.start
	} else {
		start = max(0, first.start-size.leadIn)
		if start > 0 && r[start-1] != ' ' {
			if i := indexSpace(r, start, min(start+spaceSlack, first.start)); i >= 0 {
				start = i + 1
			} else {
				start = safeCut(r, start)
			}
		}
		if first.end-start > size.length {
			start = first.start
		}
	}
	end := cutEnd(r, start, min(len(r), start+size.length), first.end)
	return start, end
}

// cutEnd moves end back to a space within spaceSlack runes, never before
// minEnd, or makes it a grapheme safe hard cut.
func cutEnd(r []rune, start, end, minEnd int) int {
	if end >= len(r) || r[end] == ' ' {
		return end
	}
	lo := max(end-spaceSlack, minEnd, start+1)
	for i := end - 1; i >= lo; i-- {
		if r[i] == ' ' {
			return i
		}
	}
	if c := safeCut(r, end); c > start {
		return c
	}
	return end
}

// indexSpace returns the first space in r[from:to], or -1.
func indexSpace(r []rune, from, to int) int {
	for i := from; i < to; i++ {
		if r[i] == ' ' {
			return i
		}
	}
	return -1
}

// extendsGrapheme reports whether c attaches to the rune before it.
func extendsGrapheme(c rune) bool {
	return unicode.IsMark(c) || c == zwj ||
		(c >= 0xFE00 && c <= 0xFE0F) || // variation selectors
		(c >= 0x1F3FB && c <= 0x1F3FF) // emoji skin tone modifiers
}

// safeCut moves a cut point back until it does not split a grapheme: the rune
// after the cut must not extend the one before, and the rune before must not
// be a joiner.
func safeCut(r []rune, i int) int {
	for i > 0 && i < len(r) && (extendsGrapheme(r[i]) || r[i-1] == zwj) {
		i--
	}
	return i
}

// cutSegments builds segments for r[start:end] with ellipses where the text
// was cut, trimming spaces next to them.
func cutSegments(r []rune, marks []span, start, end int) []Segment {
	lead := start > 0
	tail := end < len(r)
	for start < end && r[start] == ' ' {
		start++
	}
	for end > start && r[end-1] == ' ' {
		end--
	}
	var inner []span
	for _, m := range marks {
		s, e := max(m.start, start), min(m.end, end)
		if s < e {
			inner = append(inner, span{s - start, e - start})
		}
	}
	var out []Segment
	if lead {
		out = appendSegment(out, ellipsisLead, false)
	}
	for _, s := range segments(r[start:end], inner) {
		out = appendSegment(out, s.Text, s.Match)
	}
	if tail {
		out = appendSegment(out, ellipsisTail, false)
	}
	if out == nil {
		out = []Segment{}
	}
	return out
}

// segments emits alternating unmarked and marked runs. Neighbours with the
// same flag are merged and empty strings dropped, so joining the texts always
// gives string(r). The result is never nil.
func segments(r []rune, marks []span) []Segment {
	var out []Segment
	pos := 0
	for _, m := range marks {
		if m.start < pos {
			continue
		}
		out = appendSegment(out, string(r[pos:m.start]), false)
		out = appendSegment(out, string(r[m.start:m.end]), true)
		pos = m.end
	}
	out = appendSegment(out, string(r[pos:]), false)
	if out == nil {
		out = []Segment{}
	}
	return out
}

func appendSegment(out []Segment, text string, match bool) []Segment {
	if text == "" {
		return out
	}
	if n := len(out); n > 0 && out[n-1].Match == match {
		out[n-1].Text += text
		return out
	}
	return append(out, Segment{Text: text, Match: match})
}
