// Package search implements global search across a user's records: wins,
// jobs, certifications, skills, applications, review packets and tags.
//
// Matching is Postgres full text search over generated tsvector columns
// (migration 026). Highlighting is done in Go after Postgres has decided what
// matches, and is returned as text segments so the server never produces HTML.
//
// Compensation, applications.salary, certification costs and URLs, job URLs
// and review packet documents are never matched or returned. No struct in this
// package embeds a struct from another package, so a field added elsewhere can
// never leak into a search response.
package search

import (
	"time"

	"github.com/google/uuid"

	"github.com/trackmycareer/app/pkg/types"
)

// Type identifiers, in the fixed order used for palette groups and result
// page segments.
const (
	TypeWin           = "win"
	TypeJob           = "job"
	TypeCertification = "certification"
	TypeSkill         = "skill"
	TypeApplication   = "application"
	TypePacket        = "packet"
	TypeTag           = "tag"
)

// Order is the fixed type order. Callers must not modify it.
var Order = []string{TypeWin, TypeJob, TypeCertification, TypeSkill, TypeApplication, TypePacket, TypeTag}

func validType(t string) bool {
	for _, o := range Order {
		if o == t {
			return true
		}
	}
	return false
}

// Sort orders for the results page.
const (
	SortRelevance = "relevance"
	SortNewest    = "newest"
)

// Segment is one run of display text. Joining every segment's text gives
// exactly the text to display; Match marks the runs to highlight.
type Segment struct {
	Text  string `json:"text"`
	Match bool   `json:"match"`
}

// Item is one search result. Meta holds one of WinMeta, JobMeta, CertMeta,
// SkillMeta, ApplicationMeta, PacketMeta or TagMeta, chosen by Type.
type Item struct {
	Type    string      `json:"type"`
	ID      uuid.UUID   `json:"id"`
	Title   []Segment   `json:"title"`
	Snippet []Segment   `json:"snippet"`
	Date    *types.Date `json:"date"`
	Meta    any         `json:"meta"`
}

// TagRef is the public shape of a tag attached to a win.
type TagRef struct {
	ID     uuid.UUID `json:"id"`
	Name   string    `json:"name"`
	Colour string    `json:"colour"`
}

type WinMeta struct {
	Category string   `json:"category"`
	Tags     []TagRef `json:"tags"`
}

type JobMeta struct {
	Company   []Segment   `json:"company"`
	StartDate types.Date  `json:"start_date"`
	EndDate   *types.Date `json:"end_date"`
}

type CertMeta struct {
	Provider   []Segment   `json:"provider"`
	Status     string      `json:"status"`
	EarnedDate *types.Date `json:"earned_date"`
}

type SkillMeta struct {
	Category    []Segment `json:"category"`
	Proficiency int       `json:"proficiency"`
}

// ApplicationMeta deliberately has no salary field.
type ApplicationMeta struct {
	Company     []Segment   `json:"company"`
	Status      string      `json:"status"`
	AppliedDate *types.Date `json:"applied_date"`
}

type PacketMeta struct {
	PeriodStart types.Date `json:"period_start"`
	PeriodEnd   types.Date `json:"period_end"`
	RoleLabel   *string    `json:"role_label"`
}

type TagMeta struct {
	Colour   string `json:"colour"`
	WinCount int    `json:"win_count"`
}

// Group is one type's slice of palette results.
type Group struct {
	Type  string `json:"type"`
	Total int    `json:"total"`
	Items []Item `json:"items"`
}

// PaletteResult is the body of GET /search.
type PaletteResult struct {
	Searchable bool    `json:"searchable"`
	Total      int     `json:"total"`
	Groups     []Group `json:"groups"`
}

// ResultsPage is the body of GET /search/results. Counts is nil (JSON null)
// when Offset is above 0.
type ResultsPage struct {
	Searchable bool           `json:"searchable"`
	Type       string         `json:"type"`
	Counts     map[string]int `json:"counts"`
	Total      int            `json:"total"`
	Items      []Item         `json:"items"`
	Offset     int            `json:"offset"`
	NextOffset *int           `json:"next_offset"`
}

// ResultsParams are the raw query parameters of GET /search/results. An empty
// string means the parameter was not given. The service validates them.
type ResultsParams struct {
	Q        string
	Type     string
	DateFrom string
	DateTo   string
	Category string
	Tag      string
	Sort     string
	Limit    string
	Offset   string
}

// Filters narrow a search. Nil fields are unbounded. Category and TagID only
// apply to wins.
type Filters struct {
	DateFrom *time.Time
	DateTo   *time.Time
	Category *string
	TagID    *uuid.UUID
}

func (f Filters) hasDate() bool { return f.DateFrom != nil || f.DateTo != nil }

// pageQuery selects one page of one type.
type pageQuery struct {
	Type    string
	Sort    string
	Filters Filters
	Limit   int
	Offset  int
}

// pageOptions says what else to send in the same batch as a page query.
type pageOptions struct {
	// Analyse adds the lexeme lookup for Words and the numnode analysis.
	Analyse bool
	Words   []string
	// Counts adds the seven count queries with the page's filters.
	Counts bool
}

// analysis is what Postgres reports about a parsed query: how many nodes the
// combined tsquery has (0 means nothing searchable survived) and the english
// lexemes of every highlight word.
type analysis struct {
	NumNode int
	Lexemes map[string][]string
}

// pageRows is one page of rows of a single type plus the full match count.
type pageRows struct {
	Total int
	Rows  []hitRow
}

type paletteRows struct {
	Analysis analysis
	Groups   map[string]pageRows
}

type pageResult struct {
	Analysis analysis
	Counts   map[string]int
	Page     pageRows
}

// hitRow is a raw row from one of the per type queries. Each row type knows
// how to become an Item.
type hitRow interface {
	rowType() string
	toItem(h highlighter, size snippetSize) Item
}

type winRow struct {
	ID         uuid.UUID
	Title      string
	Body       *string
	Category   string
	OccurredOn time.Time
}

type jobRow struct {
	ID               uuid.UUID
	Title            string
	Company          string
	Responsibilities *string
	Notes            *string
	StartDate        time.Time
	EndDate          *time.Time
}

type certRow struct {
	ID         uuid.UUID
	Name       string
	Provider   string
	Status     string
	EarnedDate *time.Time
	StudyNotes *string
	SortDate   time.Time
}

type skillRow struct {
	ID          uuid.UUID
	Name        string
	Category    *string
	Proficiency int
	Notes       *string
}

type applicationRow struct {
	ID          uuid.UUID
	Title       string
	Company     string
	Status      string
	AppliedDate *time.Time
	Notes       *string
	SortDate    time.Time
}

type packetRow struct {
	ID          uuid.UUID
	Title       string
	RoleLabel   *string
	Intro       string
	Goals       string
	PeriodStart time.Time
	PeriodEnd   time.Time
}

type tagRow struct {
	ID       uuid.UUID
	Name     string
	Colour   string
	WinCount int
}

func (winRow) rowType() string         { return TypeWin }
func (jobRow) rowType() string         { return TypeJob }
func (certRow) rowType() string        { return TypeCertification }
func (skillRow) rowType() string       { return TypeSkill }
func (applicationRow) rowType() string { return TypeApplication }
func (packetRow) rowType() string      { return TypePacket }
func (tagRow) rowType() string         { return TypeTag }
