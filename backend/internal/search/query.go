package search

import (
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Parse errors. The service maps each to a fixed 400 message that never
// contains the query text.
var (
	ErrTooShort        = errors.New("query too short")
	ErrTooLong         = errors.New("query too long")
	ErrInvalidEncoding = errors.New("query is not valid UTF-8")
	ErrTooManyTerms    = errors.New("query has too many terms")
)

const (
	minQueryRunes = 2
	maxQueryRunes = 200
	maxOperands   = 16
)

// Parsed is a user query turned into tsquery text that is safe to pass to
// to_tsquery as a bind parameter.
type Parsed struct {
	// Full is the tsquery text for complete words and phrases, "" if none.
	Full string
	// Prefix is the tsquery text for the prefix word, "" if none.
	Prefix string
	// Words are lower cased words for highlighting, from complete words and
	// phrases.
	Words []string
	// PrefixWord is the lower cased prefix word for highlighting, "" if none.
	PrefixWord string
}

// Searchable reports whether any operand survived parsing. When it is false
// no database query is run.
func (p Parsed) Searchable() bool { return p.Full != "" || p.Prefix != "" }

// HighlightWords is Words plus PrefixWord, the list whose english lexemes are
// looked up for highlighting.
func (p Parsed) HighlightWords() []string {
	out := make([]string, 0, len(p.Words)+1)
	out = append(out, p.Words...)
	if p.PrefixWord != "" && !containsString(out, p.PrefixWord) {
		out = append(out, p.PrefixWord)
	}
	return out
}

func isJoiner(r rune) bool {
	switch r {
	case '.', '-', '_', '/', '@':
		return true
	}
	return false
}

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsMark(r) || unicode.IsDigit(r)
}

func isLetterOrDigit(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}

// isControlOrFormat covers control characters (NUL, tabs, newlines, C1) and
// format characters such as zero width joiners and direction marks.
func isControlOrFormat(r rune) bool {
	return unicode.IsControl(r) || unicode.Is(unicode.Cf, r)
}

// smartQuotes are mapped to a plain double quote before phrases are split.
var smartQuotes = strings.NewReplacer("“", `"`, "”", `"`, "„", `"`, "‟", `"`, "″", `"`)

// operand is one complete word, phrase or the prefix word.
type operand struct {
	text   string // the words, single spaced, without quotes
	quoted bool   // came from a quoted piece, so it can never be the prefix word
}

// ParseQuery turns raw user input into tsquery text. The rules are in the
// search contract, section 2.1. After sanitising, no token can contain a
// single quote or a backslash, which is what makes wrapping each operand in
// single quotes safe by construction.
func ParseQuery(raw string) (Parsed, error) {
	if !utf8.ValidString(raw) {
		return Parsed{}, ErrInvalidEncoding
	}

	s := strings.Map(func(r rune) rune {
		if isControlOrFormat(r) {
			return ' '
		}
		return r
	}, raw)
	s = strings.TrimSpace(s)

	n := utf8.RuneCountInString(s)
	if n < minQueryRunes {
		return Parsed{}, ErrTooShort
	}
	if n > maxQueryRunes {
		return Parsed{}, ErrTooLong
	}

	s = smartQuotes.Replace(s)
	pieces := strings.Split(s, `"`)
	// An odd number of quotes leaves the last piece open. The unpaired quote is
	// ignored, so the open piece joins the bare text before it.
	if (len(pieces)-1)%2 == 1 {
		last := len(pieces) - 1
		pieces[last-1] = pieces[last-1] + " " + pieces[last]
		pieces = pieces[:last]
	}

	var ops []operand
	for i, piece := range pieces {
		clean := sanitise(piece)
		if i%2 == 0 {
			for _, chunk := range strings.Fields(clean) {
				if c, ok := bareChunk(chunk); ok {
					ops = append(ops, operand{text: c})
				}
			}
			continue
		}
		if op, ok := phraseOperand(clean); ok {
			ops = append(ops, op)
		}
	}

	if len(ops) > maxOperands {
		return Parsed{}, ErrTooManyTerms
	}
	if len(ops) == 0 {
		return Parsed{}, nil
	}

	// The last operand is the prefix word when it is a bare chunk. Input that
	// ends with a phrase has no prefix word.
	var prefix *operand
	if !ops[len(ops)-1].quoted {
		prefix = &ops[len(ops)-1]
		ops = ops[:len(ops)-1]
	}

	var p Parsed
	full := make([]string, 0, len(ops))
	seen := map[string]bool{}
	for _, op := range ops {
		full = append(full, "'"+op.text+"'")
		for _, w := range wordRuns(op.text) {
			lw := strings.ToLower(w)
			if utf8.RuneCountInString(lw) < 2 || seen[lw] {
				continue
			}
			seen[lw] = true
			p.Words = append(p.Words, lw)
		}
	}
	p.Full = strings.Join(full, " & ")
	if prefix != nil {
		p.Prefix = "'" + prefix.text + "':*"
		// A one rune highlight prefix would mark almost every word, so the
		// prefix word is only kept when it has at least 2 runes.
		if runs := wordRuns(prefix.text); len(runs) > 0 {
			if w := strings.ToLower(runs[len(runs)-1]); utf8.RuneCountInString(w) >= 2 {
				p.PrefixWord = w
			}
		}
	}
	return p, nil
}

// sanitise keeps letters, marks, digits and the joiners . - _ / @ and turns
// every other rune into a space.
func sanitise(s string) string {
	return strings.Map(func(r rune) rune {
		if isWordRune(r) || isJoiner(r) {
			return r
		}
		return ' '
	}, s)
}

func trimJoiners(s string) string {
	return strings.TrimFunc(s, isJoiner)
}

func countLettersDigits(s string) int {
	n := 0
	for _, r := range s {
		if isLetterOrDigit(r) {
			n++
		}
	}
	return n
}

// bareChunk trims joiners from a whitespace separated chunk and drops it when
// fewer than 2 letters or digits remain.
func bareChunk(chunk string) (string, bool) {
	c := trimJoiners(chunk)
	if countLettersDigits(c) < 2 {
		return "", false
	}
	return c, true
}

// phraseOperand collapses the inner whitespace of a quoted piece and trims
// joiners from each word. A phrase with one word behaves as a complete word.
func phraseOperand(clean string) (operand, bool) {
	var words []string
	for _, f := range strings.Fields(clean) {
		w := trimJoiners(f)
		if countLettersDigits(w) == 0 {
			continue
		}
		words = append(words, w)
	}
	switch len(words) {
	case 0:
		return operand{}, false
	case 1:
		c, ok := bareChunk(words[0])
		if !ok {
			return operand{}, false
		}
		return operand{text: c, quoted: true}, true
	default:
		return operand{text: strings.Join(words, " "), quoted: true}, true
	}
}

// wordRuns splits s into maximal runs of letters, marks and digits.
func wordRuns(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return !isWordRune(r) })
}

func containsString(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}
