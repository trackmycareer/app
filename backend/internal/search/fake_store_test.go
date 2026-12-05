package search

import (
	"context"

	"github.com/google/uuid"
)

// fakeStore is an in-memory stand-in for the pgx repository, following the
// hand-written fake pattern used elsewhere in this codebase. rows holds the
// matches of each type, already in result order. It deliberately does not
// apply the date rule for skills and tags, so tests can check the service
// enforces it too.
type fakeStore struct {
	numNode int
	lexemes map[string][]string
	rows    map[string][]hitRow
	tags    map[uuid.UUID][]TagRef
	err     error

	calls []string
	words [][]string
	pages []pageQuery
	opts  []pageOptions
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		numNode: 1,
		lexemes: map[string][]string{},
		rows:    map[string][]hitRow{},
		tags:    map[uuid.UUID][]TagRef{},
	}
}

func (f *fakeStore) analysis() analysis {
	return analysis{NumNode: f.numNode, Lexemes: f.lexemes}
}

func (f *fakeStore) counts() map[string]int {
	out := make(map[string]int, len(Order))
	for _, typ := range Order {
		out[typ] = len(f.rows[typ])
	}
	return out
}

func (f *fakeStore) page(typ string, offset, limit int) pageRows {
	all := f.rows[typ]
	pr := pageRows{Total: len(all)}
	if offset >= len(all) {
		return pr
	}
	end := min(len(all), offset+limit)
	pr.Rows = append([]hitRow{}, all[offset:end]...)
	return pr
}

func (f *fakeStore) Palette(_ context.Context, _ uuid.UUID, _ Parsed, words []string) (paletteRows, error) {
	f.calls = append(f.calls, "palette")
	f.words = append(f.words, words)
	if f.err != nil {
		return paletteRows{}, f.err
	}
	out := paletteRows{Analysis: f.analysis(), Groups: map[string]pageRows{}}
	for _, typ := range Order {
		out.Groups[typ] = f.page(typ, 0, paletteLimit)
	}
	return out, nil
}

func (f *fakeStore) Counts(_ context.Context, _ uuid.UUID, _ Parsed, _ Filters, words []string) (analysis, map[string]int, error) {
	f.calls = append(f.calls, "counts")
	f.words = append(f.words, words)
	if f.err != nil {
		return analysis{}, nil, f.err
	}
	return f.analysis(), f.counts(), nil
}

func (f *fakeStore) Page(_ context.Context, _ uuid.UUID, _ Parsed, q pageQuery, opts pageOptions) (pageResult, error) {
	f.calls = append(f.calls, "page:"+q.Type)
	f.pages = append(f.pages, q)
	f.opts = append(f.opts, opts)
	if f.err != nil {
		return pageResult{}, f.err
	}
	res := pageResult{Page: f.page(q.Type, q.Offset, q.Limit)}
	if opts.Analyse {
		res.Analysis = f.analysis()
	}
	if opts.Counts {
		res.Counts = f.counts()
	}
	return res, nil
}

func (f *fakeStore) WinTags(_ context.Context, _ uuid.UUID, winIDs []uuid.UUID) (map[uuid.UUID][]TagRef, error) {
	f.calls = append(f.calls, "wintags")
	if f.err != nil {
		return nil, f.err
	}
	out := map[uuid.UUID][]TagRef{}
	for _, id := range winIDs {
		if t, ok := f.tags[id]; ok {
			out[id] = t
		}
	}
	return out, nil
}
