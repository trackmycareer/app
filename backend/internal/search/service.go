package search

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/trackmycareer/app/pkg/types"
)

// store is the part of the repository the service needs, so tests can use a
// fake.
type store interface {
	Palette(ctx context.Context, userID uuid.UUID, p Parsed, words []string) (paletteRows, error)
	Counts(ctx context.Context, userID uuid.UUID, p Parsed, f Filters, words []string) (analysis, map[string]int, error)
	Page(ctx context.Context, userID uuid.UUID, p Parsed, q pageQuery, opts pageOptions) (pageResult, error)
	WinTags(ctx context.Context, userID uuid.UUID, winIDs []uuid.UUID) (map[uuid.UUID][]TagRef, error)
}

// ValidationError is a 400 with a fixed message. Messages never include the
// query text.
type ValidationError struct {
	Message string
}

func (e *ValidationError) Error() string { return e.Message }

func invalid(msg string) error { return &ValidationError{Message: msg} }

const (
	paletteLimit  = 5
	defaultLimit  = 20
	maxLimit      = 50
	maxOffset     = 1000
	dateLayout    = "2006-01-02"
	typeListError = "type must be one of: win, job, certification, skill, application, packet, tag"
)

// winCategories mirrors the categories accepted by the win service.
var winCategories = map[string]bool{
	"shipped_feature": true, "positive_feedback": true, "process_improvement": true,
	"cost_saving": true, "leadership_moment": true, "general": true,
	"project": true, "publication": true, "membership": true,
}

type Service struct {
	store store
}

func NewService(s store) *Service {
	return &Service{store: s}
}

func parseError(err error) error {
	switch {
	case errors.Is(err, ErrTooShort):
		return invalid("q must be at least 2 characters")
	case errors.Is(err, ErrTooLong):
		return invalid("q must be at most 200 characters")
	case errors.Is(err, ErrInvalidEncoding):
		return invalid("q must be valid UTF-8")
	case errors.Is(err, ErrTooManyTerms):
		return invalid("q can have at most 16 words or phrases")
	}
	return err
}

// Palette returns the top matches of every type for the command palette.
func (s *Service) Palette(ctx context.Context, userID uuid.UUID, rawQ string) (PaletteResult, error) {
	p, err := ParseQuery(rawQ)
	if err != nil {
		return PaletteResult{}, parseError(err)
	}
	if !p.Searchable() {
		return emptyPalette(), nil
	}

	rows, err := s.store.Palette(ctx, userID, p, p.HighlightWords())
	if err != nil {
		return PaletteResult{}, fmt.Errorf("palette search: %w", err)
	}
	if rows.Analysis.NumNode == 0 {
		return emptyPalette(), nil
	}

	h := newHighlighter(p, rows.Analysis.Lexemes)
	out := PaletteResult{Searchable: true, Groups: make([]Group, 0, len(Order))}
	for _, typ := range Order {
		g := rows.Groups[typ]
		items, err := s.buildItems(ctx, userID, g.Rows, h, paletteSnippet)
		if err != nil {
			return PaletteResult{}, err
		}
		out.Groups = append(out.Groups, Group{Type: typ, Total: g.Total, Items: items})
		out.Total += g.Total
	}
	return out, nil
}

func emptyPalette() PaletteResult {
	out := PaletteResult{Groups: make([]Group, 0, len(Order))}
	for _, typ := range Order {
		out.Groups = append(out.Groups, Group{Type: typ, Items: []Item{}})
	}
	return out
}

// resultsRequest is a validated ResultsParams.
type resultsRequest struct {
	parsed  Parsed
	typ     string // "" when the server should choose
	filters Filters
	sort    string
	limit   int
	offset  int
}

func validateResults(rp ResultsParams) (resultsRequest, error) {
	var req resultsRequest
	p, err := ParseQuery(rp.Q)
	if err != nil {
		return req, parseError(err)
	}
	req.parsed = p

	if rp.Type != "" && !validType(rp.Type) {
		return req, invalid(typeListError)
	}
	req.typ = rp.Type

	if rp.DateFrom != "" {
		d, ok := parseDate(rp.DateFrom)
		if !ok {
			return req, invalid("date_from must be a date in YYYY-MM-DD format")
		}
		req.filters.DateFrom = &d
	}
	if rp.DateTo != "" {
		d, ok := parseDate(rp.DateTo)
		if !ok {
			return req, invalid("date_to must be a date in YYYY-MM-DD format")
		}
		req.filters.DateTo = &d
	}
	if req.filters.DateFrom != nil && req.filters.DateTo != nil && req.filters.DateFrom.After(*req.filters.DateTo) {
		return req, invalid("date_from must be on or before date_to")
	}

	if rp.Category != "" {
		if !winCategories[rp.Category] {
			return req, invalid("category is invalid")
		}
		c := rp.Category
		req.filters.Category = &c
	}
	if rp.Tag != "" {
		id, ok := parseUUID(rp.Tag)
		if !ok {
			return req, invalid("tag must be a tag id")
		}
		req.filters.TagID = &id
	}
	if (rp.Category != "" || rp.Tag != "") && rp.Type != TypeWin {
		return req, invalid("category and tag filter wins only; set type=win")
	}

	switch rp.Sort {
	case "", SortRelevance:
		req.sort = SortRelevance
	case SortNewest:
		req.sort = SortNewest
	default:
		return req, invalid("sort must be relevance or newest")
	}

	req.limit = defaultLimit
	if rp.Limit != "" {
		n, err := strconv.Atoi(rp.Limit)
		if err != nil || n < 1 || n > maxLimit {
			return req, invalid("limit must be between 1 and 50")
		}
		req.limit = n
	}
	if rp.Offset != "" {
		n, err := strconv.Atoi(rp.Offset)
		if err != nil || n < 0 || n > maxOffset {
			return req, invalid("offset must be between 0 and 1000")
		}
		req.offset = n
	}
	return req, nil
}

func parseDate(s string) (time.Time, bool) {
	if len(s) != len(dateLayout) {
		return time.Time{}, false
	}
	t, err := time.Parse(dateLayout, s)
	return t, err == nil
}

// parseUUID accepts only the canonical 36 character form.
func parseUUID(s string) (uuid.UUID, bool) {
	if len(s) != 36 {
		return uuid.UUID{}, false
	}
	id, err := uuid.Parse(s)
	return id, err == nil
}

// Results returns one page of one type for the results page.
func (s *Service) Results(ctx context.Context, userID uuid.UUID, rp ResultsParams) (ResultsPage, error) {
	req, err := validateResults(rp)
	if err != nil {
		return ResultsPage{}, err
	}
	if !req.parsed.Searchable() {
		return emptyResults(req), nil
	}

	words := req.parsed.HighlightWords()
	q := pageQuery{Type: req.typ, Sort: req.sort, Filters: req.filters, Limit: req.limit, Offset: req.offset}

	var a analysis
	var counts map[string]int
	var page pageRows

	if req.typ == "" {
		// The type is chosen from the counts, so they come first.
		a, counts, err = s.store.Counts(ctx, userID, req.parsed, req.filters, words)
		if err != nil {
			return ResultsPage{}, fmt.Errorf("search counts: %w", err)
		}
		if a.NumNode == 0 {
			return emptyResults(req), nil
		}
		s.zeroUndated(counts, req.filters)
		q.Type = chooseType(counts)
		if counts[q.Type] > 0 {
			res, err := s.store.Page(ctx, userID, req.parsed, q, pageOptions{})
			if err != nil {
				return ResultsPage{}, fmt.Errorf("search page: %w", err)
			}
			page = res.Page
		}
	} else {
		opts := pageOptions{Analyse: true, Words: words, Counts: req.offset == 0}
		res, err := s.store.Page(ctx, userID, req.parsed, q, opts)
		if err != nil {
			return ResultsPage{}, fmt.Errorf("search page: %w", err)
		}
		if res.Analysis.NumNode == 0 {
			return emptyResults(req), nil
		}
		a, counts, page = res.Analysis, res.Counts, res.Page
		s.zeroUndated(counts, req.filters)
	}

	h := newHighlighter(req.parsed, a.Lexemes)
	items, err := s.buildItems(ctx, userID, page.Rows, h, resultsSnippet)
	if err != nil {
		return ResultsPage{}, err
	}

	out := ResultsPage{
		Searchable: true,
		Type:       q.Type,
		Total:      page.Total,
		Items:      items,
		Offset:     req.offset,
	}
	if req.offset == 0 {
		out.Counts = completeCounts(counts)
	}
	// Past maxOffset the next request would be rejected, so there is no next
	// page to offer.
	if next := req.offset + len(items); len(items) > 0 && next < page.Total && next <= maxOffset {
		out.NextOffset = &next
	}
	return out, nil
}

// zeroUndated forces skill and tag counts to 0 while a date filter is set.
// The SQL already excludes them; this keeps the response right whatever the
// store does.
func (s *Service) zeroUndated(counts map[string]int, f Filters) {
	if counts == nil || !f.hasDate() {
		return
	}
	counts[TypeSkill] = 0
	counts[TypeTag] = 0
}

// chooseType picks the first type in the fixed order with a match, or win.
func chooseType(counts map[string]int) string {
	for _, typ := range Order {
		if counts[typ] > 0 {
			return typ
		}
	}
	return TypeWin
}

func completeCounts(counts map[string]int) map[string]int {
	out := make(map[string]int, len(Order))
	for _, typ := range Order {
		out[typ] = counts[typ]
	}
	return out
}

func emptyResults(req resultsRequest) ResultsPage {
	typ := req.typ
	if typ == "" {
		typ = TypeWin
	}
	out := ResultsPage{Type: typ, Items: []Item{}, Offset: req.offset}
	if req.offset == 0 {
		out.Counts = completeCounts(nil)
	}
	return out
}

// buildItems turns rows into items and attaches tags to wins.
func (s *Service) buildItems(ctx context.Context, userID uuid.UUID, rows []hitRow, h highlighter, size snippetSize) ([]Item, error) {
	items := make([]Item, 0, len(rows))
	var winIDs []uuid.UUID
	for _, r := range rows {
		if w, ok := r.(winRow); ok {
			winIDs = append(winIDs, w.ID)
		}
	}
	var tags map[uuid.UUID][]TagRef
	if len(winIDs) > 0 {
		var err error
		tags, err = s.store.WinTags(ctx, userID, winIDs)
		if err != nil {
			return nil, fmt.Errorf("search win tags: %w", err)
		}
	}
	for _, r := range rows {
		it := r.toItem(h, size)
		if meta, ok := it.Meta.(WinMeta); ok {
			if t := tags[it.ID]; t != nil {
				meta.Tags = t
			}
			it.Meta = meta
		}
		items = append(items, it)
	}
	return items, nil
}

func dateOf(t time.Time) *types.Date {
	d := types.NewDate(t)
	return &d
}

func optDate(t *time.Time) *types.Date {
	if t == nil {
		return nil
	}
	return dateOf(*t)
}

// snippetFrom returns a window around the first marked word in the first
// source that has one, or nil.
func snippetFrom(h highlighter, size snippetSize, sources ...*string) []Segment {
	for _, src := range sources {
		if src == nil {
			continue
		}
		if seg, ok := h.Snippet(*src, size); ok {
			return seg
		}
	}
	return nil
}

// optSegments marks an optional field, or returns nil when it is empty.
func optSegments(h highlighter, s *string) []Segment {
	if s == nil {
		return nil
	}
	seg := h.Segments(*s)
	if len(seg) == 0 {
		return nil
	}
	return seg
}

func (r winRow) toItem(h highlighter, size snippetSize) Item {
	snippet := snippetFrom(h, size, r.Body)
	if snippet == nil && r.Body != nil {
		snippet = leadSnippet(*r.Body, size)
	}
	return Item{
		Type: TypeWin, ID: r.ID, Title: h.Segments(r.Title), Snippet: snippet,
		Date: dateOf(r.OccurredOn),
		Meta: WinMeta{Category: r.Category, Tags: []TagRef{}},
	}
}

func (r jobRow) toItem(h highlighter, size snippetSize) Item {
	return Item{
		Type: TypeJob, ID: r.ID, Title: h.Segments(r.Title),
		Snippet: snippetFrom(h, size, r.Responsibilities, r.Notes),
		Date:    dateOf(r.StartDate),
		Meta: JobMeta{
			Company:   h.Segments(r.Company),
			StartDate: types.NewDate(r.StartDate),
			EndDate:   optDate(r.EndDate),
		},
	}
}

func (r certRow) toItem(h highlighter, size snippetSize) Item {
	return Item{
		Type: TypeCertification, ID: r.ID, Title: h.Segments(r.Name),
		Snippet: snippetFrom(h, size, r.StudyNotes),
		Date:    dateOf(r.SortDate),
		Meta: CertMeta{
			Provider:   h.Segments(r.Provider),
			Status:     r.Status,
			EarnedDate: optDate(r.EarnedDate),
		},
	}
}

func (r skillRow) toItem(h highlighter, size snippetSize) Item {
	return Item{
		Type: TypeSkill, ID: r.ID, Title: h.Segments(r.Name),
		Snippet: snippetFrom(h, size, r.Notes),
		Meta:    SkillMeta{Category: optSegments(h, r.Category), Proficiency: r.Proficiency},
	}
}

func (r applicationRow) toItem(h highlighter, size snippetSize) Item {
	return Item{
		Type: TypeApplication, ID: r.ID, Title: h.Segments(r.Title),
		Snippet: snippetFrom(h, size, r.Notes),
		Date:    dateOf(r.SortDate),
		Meta: ApplicationMeta{
			Company:     h.Segments(r.Company),
			Status:      r.Status,
			AppliedDate: optDate(r.AppliedDate),
		},
	}
}

func (r packetRow) toItem(h highlighter, size snippetSize) Item {
	return Item{
		Type: TypePacket, ID: r.ID, Title: h.Segments(r.Title),
		Snippet: snippetFrom(h, size, &r.Intro, &r.Goals),
		Date:    dateOf(r.PeriodEnd),
		Meta: PacketMeta{
			PeriodStart: types.NewDate(r.PeriodStart),
			PeriodEnd:   types.NewDate(r.PeriodEnd),
			RoleLabel:   r.RoleLabel,
		},
	}
}

func (r tagRow) toItem(h highlighter, _ snippetSize) Item {
	return Item{
		Type: TypeTag, ID: r.ID, Title: h.Segments(r.Name),
		Meta: TagMeta{Colour: r.Colour, WinCount: r.WinCount},
	}
}
