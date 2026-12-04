package packet

import (
	"time"

	"github.com/google/uuid"

	"github.com/trackmycareer/app/pkg/types"
)

// Every struct in this file is part of the allow list described in the API
// contract (docs/superpowers/specs/2026-11-09-review-packet-api-contract.md).
// Packets are never built from export.ExportData or the win, certification and
// skill models, so a field added there can never leak into a shared document.

const (
	TypeWin           = "win"
	TypeCertification = "certification"
	TypeSkill         = "skill"

	TemplateBragDoc       = "brag_doc"
	TemplateByTag         = "by_tag"
	TemplateChronological = "chronological"

	LinkActive  = "active"
	LinkExpired = "expired"
	LinkRevoked = "revoked"

	StatusCurrent = "current"
	StatusEdited  = "edited"
	StatusDeleted = "deleted"
)

// TagRef is a tag as saved on a packet win item.
type TagRef struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

// EvidenceRef points a skill at a win or certification. Job evidence is never
// represented.
type EvidenceRef struct {
	SourceType string    `json:"source_type"`
	SourceID   uuid.UUID `json:"source_id"`
}

// WinContent is the saved, allow-listed copy of a win.
type WinContent struct {
	Title       string     `json:"title"`
	Description *string    `json:"description"`
	OccurredOn  types.Date `json:"occurred_on"`
	Category    string     `json:"category"`
	Tags        []TagRef   `json:"tags"`
}

// CertContent is the saved, allow-listed copy of a certification.
type CertContent struct {
	Name       string      `json:"name"`
	Provider   string      `json:"provider"`
	Status     string      `json:"status"`
	EarnedDate *types.Date `json:"earned_date"`
}

// SkillContent is the saved, allow-listed copy of a skill: its name and every
// win or certification evidence reference as of the last save.
type SkillContent struct {
	Name     string        `json:"name"`
	Evidence []EvidenceRef `json:"evidence"`
}

// Item is one stored curation row. Exactly one of Win, Cert and Skill is set,
// matching SourceType.
type Item struct {
	ID            uuid.UUID
	SourceType    string
	SourceID      uuid.UUID
	Included      bool
	HighlightRank *int
	Note          *string
	Win           *WinContent
	Cert          *CertContent
	Skill         *SkillContent
}

func (it Item) key() itemKey { return itemKey{it.SourceType, it.SourceID} }

type itemKey struct {
	sourceType string
	sourceID   uuid.UUID
}

// Packet is a stored packet row.
type Packet struct {
	ID               uuid.UUID
	UserID           uuid.UUID
	Title            string
	PeriodPreset     string
	PeriodStart      types.Date
	PeriodEnd        types.Date
	Template         string
	TagSectionIDs    []uuid.UUID
	Intro            string
	Goals            string
	Document         Document
	CreatedAt        time.Time
	UpdatedAt        time.Time
	ContentUpdatedAt *time.Time
	// RoleJobID limits the packet to one role's wins; it is NULL when the
	// packet is not limited or its role was deleted. RoleLabel is the live
	// role's label when it exists, else the snapshot saved with the packet.
	RoleJobID *uuid.UUID
	RoleLabel *string
}

// roleDeleted reports a packet that was limited to a role that no longer
// exists. Such a packet must never widen to every win in the period.
func (p Packet) roleDeleted() bool { return p.RoleJobID == nil && p.RoleLabel != nil }

/* ------------------------------- document -------------------------------- */

// Document is the snapshot exactly as both the owner and the viewer receive it.
type Document struct {
	Title          string            `json:"title"`
	SenderName     string            `json:"sender_name"`
	PeriodStart    types.Date        `json:"period_start"`
	PeriodEnd      types.Date        `json:"period_end"`
	Template       string            `json:"template"`
	Intro          string            `json:"intro"`
	Goals          string            `json:"goals"`
	UpdatedOn      *types.Date       `json:"updated_on"`
	Highlights     []DocumentItem    `json:"highlights"`
	Sections       []DocumentSection `json:"sections"`
	Certifications []DocumentCert    `json:"certifications"`
	Skills         []DocumentSkill   `json:"skills"`
}

type DocumentItem struct {
	ID          uuid.UUID  `json:"id"`
	Title       string     `json:"title"`
	Description *string    `json:"description"`
	OccurredOn  types.Date `json:"occurred_on"`
	Category    string     `json:"category"`
	Tags        []string   `json:"tags"`
	Note        *string    `json:"note"`
}

type DocumentSection struct {
	Key   string         `json:"key"`
	Title string         `json:"title"`
	Items []DocumentItem `json:"items"`
}

type DocumentCert struct {
	ID         uuid.UUID   `json:"id"`
	Name       string      `json:"name"`
	Provider   string      `json:"provider"`
	Status     string      `json:"status"`
	EarnedDate *types.Date `json:"earned_date"`
}

type DocumentSkill struct {
	ID       uuid.UUID `json:"id"`
	Name     string    `json:"name"`
	Evidence []string  `json:"evidence"`
}

/* ------------------------------- responses ------------------------------- */

type LinkCounts struct {
	Active  int `json:"active"`
	Expired int `json:"expired"`
	Revoked int `json:"revoked"`
}

type Drift struct {
	Edited  int `json:"edited"`
	Added   int `json:"added"`
	Deleted int `json:"deleted"`
}

type Summary struct {
	ID               uuid.UUID  `json:"id"`
	Title            string     `json:"title"`
	PeriodStart      types.Date `json:"period_start"`
	PeriodEnd        types.Date `json:"period_end"`
	PeriodPreset     string     `json:"period_preset"`
	Template         string     `json:"template"`
	ItemCount        int        `json:"item_count"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
	ContentUpdatedAt *time.Time `json:"content_updated_at"`
	Links            LinkCounts `json:"links"`
	AnyActiveOpened  bool       `json:"any_active_opened"`
	DriftCount       int        `json:"drift_count"`
	// Owner only: never copied into Document or SharedPacket.
	RoleJobID   *uuid.UUID `json:"role_job_id"`
	RoleLabel   *string    `json:"role_label"`
	RoleDeleted bool       `json:"role_deleted"`
}

type Detail struct {
	Summary
	Intro         string         `json:"intro"`
	Goals         string         `json:"goals"`
	TagSectionIDs []uuid.UUID    `json:"tag_section_ids"`
	Document      Document       `json:"document"`
	Items         []ItemResponse `json:"items"`
	Drift         Drift          `json:"drift"`
}

type ItemResponse struct {
	SourceType    string        `json:"source_type"`
	SourceID      uuid.UUID     `json:"source_id"`
	Included      bool          `json:"included"`
	HighlightRank *int          `json:"highlight_rank"`
	Note          *string       `json:"note"`
	SourceStatus  string        `json:"source_status"`
	Win           *WinContent   `json:"win,omitempty"`
	Certification *CertContent  `json:"certification,omitempty"`
	Skill         *SkillContent `json:"skill,omitempty"`
}

/* --------------------------------- source -------------------------------- */

type SourceTag struct {
	ID     uuid.UUID `json:"id"`
	Name   string    `json:"name"`
	Colour string    `json:"colour"`
}

type SourceWin struct {
	ID          uuid.UUID   `json:"id"`
	Title       string      `json:"title"`
	Description *string     `json:"description"`
	OccurredOn  types.Date  `json:"occurred_on"`
	Category    string      `json:"category"`
	Tags        []SourceTag `json:"tags"`
	// jobID is unexported so it is never marshalled.
	jobID *uuid.UUID
}

type SourceCert struct {
	ID         uuid.UUID   `json:"id"`
	Name       string      `json:"name"`
	Provider   string      `json:"provider"`
	Status     string      `json:"status"`
	EarnedDate *types.Date `json:"earned_date"`
}

type SourceSkill struct {
	ID       uuid.UUID     `json:"id"`
	Name     string        `json:"name"`
	Evidence []EvidenceRef `json:"evidence"`
}

type SourceCounts struct {
	Wins           int `json:"wins"`
	Certifications int `json:"certifications"`
	Skills         int `json:"skills"`
}

type Source struct {
	Wins            []SourceWin   `json:"wins"`
	Certifications  []SourceCert  `json:"certifications"`
	Skills          []SourceSkill `json:"skills"`
	Counts          SourceCounts  `json:"counts"`
	LatestWinBefore *types.Date   `json:"latest_win_before"`
	// UnlinkedWinCount is the number of wins in the period with no role,
	// whatever role the source was filtered by.
	UnlinkedWinCount int `json:"unlinked_win_count"`
}

// CurrentSources holds the live, allow-listed state of the sources a write or
// drift check refers to, keyed by source id. Absent keys mean the row does not
// exist for this user.
type CurrentSources struct {
	Wins   map[uuid.UUID]WinContent
	Certs  map[uuid.UUID]CertContent
	Skills map[uuid.UUID]SkillContent
	// WinRoles maps a win to its current role. Unlinked wins are absent. It is
	// kept apart from WinContent so the role never enters a saved item.
	WinRoles map[uuid.UUID]uuid.UUID
}

/* ---------------------------------- write -------------------------------- */

type WriteItem struct {
	SourceType    string  `json:"source_type"`
	SourceID      string  `json:"source_id"`
	Included      bool    `json:"included"`
	HighlightRank *int    `json:"highlight_rank"`
	Note          *string `json:"note"`
}

type WriteRequest struct {
	Title          string   `json:"title"`
	PeriodPreset   string   `json:"period_preset"`
	PeriodStart    string   `json:"period_start"`
	PeriodEnd      string   `json:"period_end"`
	Template       string   `json:"template"`
	TagSectionIDs  []string `json:"tag_section_ids"`
	Intro          string   `json:"intro"`
	Goals          string   `json:"goals"`
	RefreshContent bool     `json:"refresh_content"`
	// RoleJobID limits the packet to one role's wins and null means every win
	// in the period. An absent key means no role on create and keeps the
	// stored role on update, so a client that predates the field never clears
	// it by accident.
	RoleJobID optional[string] `json:"role_job_id"`
	Items     []WriteItem      `json:"items"`
}

/* ---------------------------------- links -------------------------------- */

// Link is a stored share link. The token hash is deliberately absent.
type Link struct {
	ID            uuid.UUID
	PacketID      uuid.UUID
	UserID        uuid.UUID
	Label         string
	CreatedAt     time.Time
	ExpiresAt     time.Time
	RevokedAt     *time.Time
	FirstOpenedAt *time.Time
	LastOpenedAt  *time.Time
	OpenCount     int
}

type LinkResponse struct {
	ID            uuid.UUID  `json:"id"`
	Label         string     `json:"label"`
	CreatedAt     time.Time  `json:"created_at"`
	ExpiresAt     time.Time  `json:"expires_at"`
	RevokedAt     *time.Time `json:"revoked_at"`
	FirstOpenedAt *time.Time `json:"first_opened_at"`
	LastOpenedAt  *time.Time `json:"last_opened_at"`
	OpenCount     int        `json:"open_count"`
	Status        string     `json:"status"`
}

type CreatedLink struct {
	Link LinkResponse `json:"link"`
	URL  string       `json:"url"`
}

// SharedLink is what the viewer lookup returns: just enough to decide whether
// the link is usable and to render the document.
type SharedLink struct {
	LinkID    uuid.UUID
	OwnerID   uuid.UUID
	ExpiresAt time.Time
	RevokedAt *time.Time
	Document  Document
}

// SharedPacket is the public viewer response.
type SharedPacket struct {
	Document  Document  `json:"document"`
	ExpiresAt time.Time `json:"expires_at"`
}
