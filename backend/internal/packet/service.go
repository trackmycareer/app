package packet

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/trackmycareer/app/pkg/types"
)

const (
	maxTitleLen      = 120
	maxLongTextLen   = 4000
	maxNoteLen       = 500
	maxLabelLen      = 60
	maxItems         = 2000
	maxTagSections   = 50
	maxHighlights    = 5
	maxPeriodMonths  = 24
	maxActiveLinks   = 20
	maxPackets       = 100
	maxSourceWins    = 1000
	dbTimeout        = 10 * time.Second
	errItemsNotFound = "one or more items could not be found"
)

var (
	validPresets   = map[string]bool{"current_job": true, "last_quarter": true, "last_6_months": true, "custom": true}
	validTemplates = map[string]bool{TemplateBragDoc: true, TemplateByTag: true, TemplateChronological: true}
	validSources   = map[string]bool{TypeWin: true, TypeCertification: true, TypeSkill: true}
	validExpiries  = map[int]bool{7: true, 30: true, 90: true}
)

// ErrNotFound is returned for anything missing or owned by another user. The
// two cases are deliberately indistinguishable.
var ErrNotFound = errors.New("not found")

// ErrUnavailable is the single error the public viewer returns for every kind
// of unusable link.
var ErrUnavailable = errors.New("not found")

// ValidationError carries a message that is safe to show the user (422).
type ValidationError struct{ msg string }

func (e *ValidationError) Error() string { return e.msg }

func invalid(format string, args ...any) error {
	return &ValidationError{msg: fmt.Sprintf(format, args...)}
}

// ErrRoleNotFound is returned when a packet's role is unknown or another
// user's. It is a ValidationError so the builder can show it inline (422).
var ErrRoleNotFound error = &ValidationError{msg: "role not found"}

var errRoleDeletedChoose error = &ValidationError{
	msg: "the role this packet was limited to has been deleted. Choose a role or include all wins",
}

// sourceRows is the raw builder source for a date range, before the skill
// evidence is narrowed to the returned wins and certifications.
type sourceRows struct {
	Wins             []SourceWin
	Certs            []SourceCert
	Skills           []SourceSkill
	LatestWinBefore  *types.Date
	UnlinkedWinCount int
}

type linkStats struct {
	Counts          LinkCounts
	AnyActiveOpened bool
}

// repo is the persistence surface the service depends on. Every method that
// takes a userID scopes its query by it.
type repo interface {
	ListPackets(ctx context.Context, userID uuid.UUID) ([]Packet, error)
	GetPacket(ctx context.Context, userID, id uuid.UUID) (Packet, error)
	ListItems(ctx context.Context, userID uuid.UUID, packetIDs []uuid.UUID) (map[uuid.UUID][]Item, error)
	AddedWinCounts(ctx context.Context, userID uuid.UUID, packetIDs []uuid.UUID) (map[uuid.UUID]int, error)
	LinkStats(ctx context.Context, userID uuid.UUID, packetIDs []uuid.UUID, now time.Time) (map[uuid.UUID]linkStats, error)
	CurrentSources(ctx context.Context, userID uuid.UUID, winIDs, certIDs, skillIDs []uuid.UUID) (CurrentSources, error)
	TagNames(ctx context.Context, userID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]string, error)
	UserName(ctx context.Context, userID uuid.UUID) (string, error)
	SourceWindow(ctx context.Context, userID uuid.UUID, from, to types.Date, roleID *uuid.UUID, winLimit int) (sourceRows, error)
	CreatePacket(ctx context.Context, p *Packet, items []Item) error
	UpdatePacket(ctx context.Context, p *Packet, items []Item) error
	DeletePacket(ctx context.Context, userID, id uuid.UUID) error
	PacketExists(ctx context.Context, userID, id uuid.UUID) (bool, error)
	CountPackets(ctx context.Context, userID uuid.UUID) (int, error)

	ListLinks(ctx context.Context, userID, packetID uuid.UUID) ([]Link, error)
	CountActiveLinks(ctx context.Context, userID, packetID uuid.UUID, now time.Time) (int, error)
	CreateLink(ctx context.Context, l *Link, tokenHash []byte) error
	GetLink(ctx context.Context, userID, packetID, linkID uuid.UUID) (Link, error)
	SetLinkExpiry(ctx context.Context, userID, packetID, linkID uuid.UUID, expiresAt time.Time) (Link, error)
	RevokeLink(ctx context.Context, userID, packetID, linkID uuid.UUID, now time.Time) (Link, error)
	FindLinkByHash(ctx context.Context, tokenHash []byte, now time.Time) (SharedLink, error)
	RecordOpen(ctx context.Context, linkID uuid.UUID, now time.Time) error
}

type Service struct {
	repo        repo
	frontendURL string
	now         func() time.Time
}

func NewService(r repo, frontendURL string) *Service {
	return &Service{repo: r, frontendURL: frontendURL, now: time.Now}
}

/* ------------------------------- packets --------------------------------- */

func (s *Service) List(ctx context.Context, userID uuid.UUID) ([]Summary, error) {
	ctx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()

	packets, err := s.repo.ListPackets(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("listing packets: %w", err)
	}
	out := make([]Summary, 0, len(packets))
	if len(packets) == 0 {
		return out, nil
	}

	ids := make([]uuid.UUID, 0, len(packets))
	for _, p := range packets {
		ids = append(ids, p.ID)
	}
	items, err := s.repo.ListItems(ctx, userID, ids)
	if err != nil {
		return nil, fmt.Errorf("listing packet items: %w", err)
	}
	var all []Item
	for _, its := range items {
		all = append(all, its...)
	}
	cur, err := s.currentFor(ctx, userID, all)
	if err != nil {
		return nil, err
	}
	added, err := s.repo.AddedWinCounts(ctx, userID, ids)
	if err != nil {
		return nil, fmt.Errorf("counting added wins: %w", err)
	}
	stats, err := s.repo.LinkStats(ctx, userID, ids, s.now())
	if err != nil {
		return nil, fmt.Errorf("loading link stats: %w", err)
	}

	for _, p := range packets {
		drift, _ := computeDrift(items[p.ID], cur, added[p.ID])
		out = append(out, summarise(p, items[p.ID], stats[p.ID], drift))
	}
	return out, nil
}

func (s *Service) Get(ctx context.Context, userID, id uuid.UUID) (Detail, error) {
	ctx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()
	return s.detail(ctx, userID, id)
}

func (s *Service) detail(ctx context.Context, userID, id uuid.UUID) (Detail, error) {
	p, err := s.repo.GetPacket(ctx, userID, id)
	if err != nil {
		return Detail{}, err
	}
	ids := []uuid.UUID{p.ID}
	itemsByPacket, err := s.repo.ListItems(ctx, userID, ids)
	if err != nil {
		return Detail{}, fmt.Errorf("listing packet items: %w", err)
	}
	items := itemsByPacket[p.ID]
	cur, err := s.currentFor(ctx, userID, items)
	if err != nil {
		return Detail{}, err
	}
	added, err := s.repo.AddedWinCounts(ctx, userID, ids)
	if err != nil {
		return Detail{}, fmt.Errorf("counting added wins: %w", err)
	}
	stats, err := s.repo.LinkStats(ctx, userID, ids, s.now())
	if err != nil {
		return Detail{}, fmt.Errorf("loading link stats: %w", err)
	}

	drift, statuses := computeDrift(items, cur, added[p.ID])
	resp := make([]ItemResponse, 0, len(items))
	for _, it := range items {
		resp = append(resp, ItemResponse{
			SourceType:    it.SourceType,
			SourceID:      it.SourceID,
			Included:      it.Included,
			HighlightRank: it.HighlightRank,
			Note:          it.Note,
			SourceStatus:  statuses[it.ID],
			Win:           it.Win,
			Certification: it.Cert,
			Skill:         it.Skill,
		})
	}
	tagIDs := p.TagSectionIDs
	if tagIDs == nil {
		tagIDs = []uuid.UUID{}
	}
	return Detail{
		Summary:       summarise(p, items, stats[p.ID], drift),
		Intro:         p.Intro,
		Goals:         p.Goals,
		TagSectionIDs: tagIDs,
		Document:      p.Document,
		Items:         resp,
		Drift:         drift,
	}, nil
}

func summarise(p Packet, items []Item, st linkStats, d Drift) Summary {
	return Summary{
		ID:               p.ID,
		Title:            p.Title,
		PeriodStart:      p.PeriodStart,
		PeriodEnd:        p.PeriodEnd,
		PeriodPreset:     p.PeriodPreset,
		Template:         p.Template,
		ItemCount:        itemCount(items),
		CreatedAt:        p.CreatedAt.UTC(),
		UpdatedAt:        p.UpdatedAt.UTC(),
		ContentUpdatedAt: utcPtr(p.ContentUpdatedAt),
		Links:            st.Counts,
		AnyActiveOpened:  st.AnyActiveOpened,
		DriftCount:       d.Edited + d.Added + d.Deleted,
		RoleJobID:        p.RoleJobID,
		RoleLabel:        p.RoleLabel,
		RoleDeleted:      p.roleDeleted(),
	}
}

func (s *Service) currentFor(ctx context.Context, userID uuid.UUID, items []Item) (CurrentSources, error) {
	var wins, certs, skills []uuid.UUID
	for _, it := range items {
		switch it.SourceType {
		case TypeWin:
			wins = append(wins, it.SourceID)
		case TypeCertification:
			certs = append(certs, it.SourceID)
		case TypeSkill:
			skills = append(skills, it.SourceID)
		}
	}
	cur, err := s.repo.CurrentSources(ctx, userID, wins, certs, skills)
	if err != nil {
		return CurrentSources{}, fmt.Errorf("loading current sources: %w", err)
	}
	return cur, nil
}

// Source returns everything the builder needs for a date range. A non-nil
// roleID limits wins, the skills derived from them and the counts to that
// role; certifications are unchanged. Because certifications are not limited,
// a skill whose only evidence is a certification in the period is still
// returned under a role, and its win evidence is narrowed to the role's wins.
func (s *Service) Source(ctx context.Context, userID uuid.UUID, fromRaw, toRaw string, roleID *uuid.UUID) (Source, error) {
	from, to, err := validatePeriod(fromRaw, toRaw)
	if err != nil {
		return Source{}, err
	}

	ctx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()

	rows, err := s.repo.SourceWindow(ctx, userID, from, to, roleID, maxSourceWins+1)
	if errors.Is(err, ErrRoleNotFound) {
		return Source{}, err
	}
	if err != nil {
		return Source{}, fmt.Errorf("loading packet source: %w", err)
	}
	if len(rows.Wins) > maxSourceWins {
		slog.Warn("packet source win cap reached", "user_id", userID, "cap", maxSourceWins)
		rows.Wins = rows.Wins[:maxSourceWins]
	}
	return narrowSource(rows), nil
}

// narrowSource keeps only skill evidence that points at a returned win or
// certification, and drops skills left with none.
func narrowSource(rows sourceRows) Source {
	out := Source{
		Wins:             rows.Wins,
		Certifications:   rows.Certs,
		Skills:           []SourceSkill{},
		LatestWinBefore:  rows.LatestWinBefore,
		UnlinkedWinCount: rows.UnlinkedWinCount,
	}
	if out.Wins == nil {
		out.Wins = []SourceWin{}
	}
	if out.Certifications == nil {
		out.Certifications = []SourceCert{}
	}

	present := make(map[itemKey]bool, len(out.Wins)+len(out.Certifications))
	for _, w := range out.Wins {
		present[itemKey{TypeWin, w.ID}] = true
	}
	for _, c := range out.Certifications {
		present[itemKey{TypeCertification, c.ID}] = true
		if c.Status == "passed" || c.Status == "expired" {
			out.Counts.Certifications++
		}
	}
	for _, sk := range rows.Skills {
		var ev []EvidenceRef
		for _, e := range sk.Evidence {
			if present[itemKey{e.SourceType, e.SourceID}] {
				ev = append(ev, e)
			}
		}
		if len(ev) > 0 {
			out.Skills = append(out.Skills, SourceSkill{ID: sk.ID, Name: sk.Name, Evidence: ev})
		}
	}
	out.Counts.Wins = len(out.Wins)
	out.Counts.Skills = len(out.Skills)
	return out
}

func (s *Service) Create(ctx context.Context, userID uuid.UUID, req WriteRequest) (Detail, error) {
	v, err := validateWrite(req)
	if err != nil {
		return Detail{}, err
	}

	ctx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()

	// The cap bounds what a single export has to load. Two concurrent creates
	// can each pass the check, so it is a soft limit, as with share links.
	n, err := s.repo.CountPackets(ctx, userID)
	if err != nil {
		return Detail{}, fmt.Errorf("counting packets: %w", err)
	}
	if n >= maxPackets {
		return Detail{}, invalid("you can have at most %d packets", maxPackets)
	}

	// refresh_content is meaningless on create: every item is new.
	v.refresh = false
	p := &Packet{ID: uuid.New(), UserID: userID}
	items, err := s.write(ctx, p, nil, v, nil)
	if err != nil {
		return Detail{}, err
	}
	if err := s.repo.CreatePacket(ctx, p, items); err != nil {
		if errors.Is(err, ErrRoleNotFound) {
			return Detail{}, err
		}
		return Detail{}, fmt.Errorf("creating packet: %w", err)
	}
	return s.detail(ctx, userID, p.ID)
}

func (s *Service) Update(ctx context.Context, userID, id uuid.UUID, req WriteRequest) (Detail, error) {
	ctx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()

	existing, err := s.repo.GetPacket(ctx, userID, id)
	if err != nil {
		return Detail{}, err
	}
	v, err := validateWrite(req)
	if err != nil {
		return Detail{}, err
	}
	if err := keepRoleWhenAbsent(&v, existing); err != nil {
		return Detail{}, err
	}
	stored, err := s.repo.ListItems(ctx, userID, []uuid.UUID{id})
	if err != nil {
		return Detail{}, fmt.Errorf("listing packet items: %w", err)
	}

	now := s.now().UTC()
	today := types.NewDate(time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC))
	p := &existing
	p.ContentUpdatedAt = &now
	items, err := s.write(ctx, p, stored[id], v, &today)
	if err != nil {
		return Detail{}, err
	}
	if err := s.repo.UpdatePacket(ctx, p, items); err != nil {
		return Detail{}, err
	}
	return s.detail(ctx, userID, id)
}

// keepRoleWhenAbsent applies the stored role when an update omits role_job_id.
// A deleted role cannot be kept: keeping it would mean dropping every live win
// and clearing it would widen the packet, so the user has to choose.
func keepRoleWhenAbsent(v *validWrite, existing Packet) error {
	if v.roleSet {
		return nil
	}
	if existing.roleDeleted() {
		return errRoleDeletedChoose
	}
	v.roleID = existing.RoleJobID
	return nil
}

// write resolves the items and builds the snapshot onto p. Nothing from the
// request is trusted as content: titles, descriptions and names always come
// from the user's own rows or from what was saved before.
func (s *Service) write(ctx context.Context, p *Packet, stored []Item, v validWrite, updatedOn *types.Date) ([]Item, error) {
	var tagNames map[uuid.UUID]string
	if v.template == TemplateByTag && len(v.tagIDs) > 0 {
		names, err := s.repo.TagNames(ctx, p.UserID, v.tagIDs)
		if err != nil {
			return nil, fmt.Errorf("loading tags: %w", err)
		}
		if len(names) != len(v.tagIDs) {
			return nil, invalid("one or more tags could not be found")
		}
		tagNames = names
	}

	var wins, certs, skills []uuid.UUID
	for _, it := range v.items {
		switch it.key.sourceType {
		case TypeWin:
			wins = append(wins, it.key.sourceID)
		case TypeCertification:
			certs = append(certs, it.key.sourceID)
		case TypeSkill:
			skills = append(skills, it.key.sourceID)
		}
	}
	cur, err := s.repo.CurrentSources(ctx, p.UserID, wins, certs, skills)
	if err != nil {
		return nil, fmt.Errorf("loading current sources: %w", err)
	}

	items, err := resolveItems(v, stored, cur)
	if err != nil {
		return nil, err
	}

	name, err := s.repo.UserName(ctx, p.UserID)
	if err != nil {
		return nil, fmt.Errorf("loading sender name: %w", err)
	}

	p.Title = v.title
	p.PeriodPreset = v.preset
	p.PeriodStart = v.start
	p.PeriodEnd = v.end
	p.Template = v.template
	p.TagSectionIDs = v.tagIDs
	p.Intro = v.intro
	p.Goals = v.goals
	p.RoleJobID = v.roleID
	p.Document = buildDocument(documentInput{
		Title:         v.title,
		SenderName:    name,
		PeriodStart:   v.start,
		PeriodEnd:     v.end,
		Template:      v.template,
		TagSectionIDs: v.tagIDs,
		TagNames:      tagNames,
		Intro:         v.intro,
		Goals:         v.goals,
		UpdatedOn:     updatedOn,
		Items:         items,
	})
	return items, nil
}

func (s *Service) Delete(ctx context.Context, userID, id uuid.UUID) error {
	ctx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()
	return s.repo.DeletePacket(ctx, userID, id)
}

/* ------------------------------ validation ------------------------------- */

type validItem struct {
	key      itemKey
	included bool
	rank     *int
	note     *string
}

type validWrite struct {
	title, preset, template, intro, goals string
	start, end                            types.Date
	tagIDs                                []uuid.UUID
	refresh                               bool
	roleSet                               bool // role_job_id key was present
	roleID                                *uuid.UUID
	items                                 []validItem
}

func runeLen(s string) int { return utf8.RuneCountInString(s) }

// addMonthsClamped matches the frontend's addMonths: the day is clamped to the
// last day of the target month rather than overflowing into the next.
func addMonthsClamped(d time.Time, months int) time.Time {
	first := time.Date(d.Year(), d.Month()+time.Month(months), 1, 0, 0, 0, 0, time.UTC)
	lastDay := first.AddDate(0, 1, -1).Day()
	day := d.Day()
	if day > lastDay {
		day = lastDay
	}
	return time.Date(first.Year(), first.Month(), day, 0, 0, 0, 0, time.UTC)
}

func validatePeriod(fromRaw, toRaw string) (types.Date, types.Date, error) {
	from, err := types.ParseDate(strings.TrimSpace(fromRaw))
	if err != nil {
		return types.Date{}, types.Date{}, invalid("a valid start date is required")
	}
	to, err := types.ParseDate(strings.TrimSpace(toRaw))
	if err != nil {
		return types.Date{}, types.Date{}, invalid("a valid end date is required")
	}
	if to.Before(from.Time) {
		return types.Date{}, types.Date{}, invalid("the end date must be on or after the start date")
	}
	if to.After(addMonthsClamped(from.Time, maxPeriodMonths)) {
		return types.Date{}, types.Date{}, invalid("periods can be up to %d months long", maxPeriodMonths)
	}
	return from, to, nil
}

func validateWrite(req WriteRequest) (validWrite, error) {
	v := validWrite{
		title:    strings.TrimSpace(req.Title),
		preset:   req.PeriodPreset,
		template: req.Template,
		intro:    strings.TrimSpace(req.Intro),
		goals:    strings.TrimSpace(req.Goals),
		refresh:  req.RefreshContent,
		tagIDs:   []uuid.UUID{},
	}

	if v.title == "" {
		return v, invalid("title is required")
	}
	if runeLen(v.title) > maxTitleLen {
		return v, invalid("title must be at most %d characters", maxTitleLen)
	}
	start, end, err := validatePeriod(req.PeriodStart, req.PeriodEnd)
	if err != nil {
		return v, err
	}
	v.start, v.end = start, end
	if !validPresets[v.preset] {
		return v, invalid("period_preset must be one of: current_job, last_quarter, last_6_months, custom")
	}
	if !validTemplates[v.template] {
		return v, invalid("template must be one of: brag_doc, by_tag, chronological")
	}
	if runeLen(v.intro) > maxLongTextLen {
		return v, invalid("intro must be at most %d characters", maxLongTextLen)
	}
	if runeLen(v.goals) > maxLongTextLen {
		return v, invalid("goals must be at most %d characters", maxLongTextLen)
	}

	v.roleSet = req.RoleJobID.Set
	if req.RoleJobID.Value != nil {
		if raw := strings.TrimSpace(*req.RoleJobID.Value); raw != "" {
			id, err := uuid.Parse(raw)
			if err != nil {
				return v, ErrRoleNotFound
			}
			v.roleID = &id
		}
	}

	if v.template == TemplateByTag {
		if len(req.TagSectionIDs) > maxTagSections {
			return v, invalid("at most %d tag sections are allowed", maxTagSections)
		}
		seen := make(map[uuid.UUID]bool, len(req.TagSectionIDs))
		for _, raw := range req.TagSectionIDs {
			id, err := uuid.Parse(raw)
			if err != nil {
				return v, invalid("one or more tags could not be found")
			}
			if seen[id] {
				return v, invalid("tag sections must not repeat")
			}
			seen[id] = true
			v.tagIDs = append(v.tagIDs, id)
		}
	}

	if len(req.Items) > maxItems {
		return v, invalid("a packet can hold at most %d items", maxItems)
	}
	seen := make(map[itemKey]bool, len(req.Items))
	ranks := make(map[int]bool, maxHighlights)
	for _, raw := range req.Items {
		if !validSources[raw.SourceType] {
			return v, invalid("source_type must be one of: win, certification, skill")
		}
		id, err := uuid.Parse(raw.SourceID)
		if err != nil {
			return v, invalid(errItemsNotFound)
		}
		k := itemKey{raw.SourceType, id}
		if seen[k] {
			return v, invalid("items must not repeat")
		}
		seen[k] = true

		it := validItem{key: k, included: raw.Included}
		if raw.SourceType == TypeWin {
			if raw.Note != nil {
				note := strings.TrimSpace(*raw.Note)
				if runeLen(note) > maxNoteLen {
					return v, invalid("notes must be at most %d characters", maxNoteLen)
				}
				if note != "" {
					it.note = &note
				}
			}
		}
		if raw.HighlightRank != nil {
			r := *raw.HighlightRank
			switch {
			case raw.SourceType != TypeWin:
				return v, invalid("only wins can be highlighted")
			case !raw.Included:
				return v, invalid("only included wins can be highlighted")
			case r < 1 || r > maxHighlights:
				return v, invalid("highlight_rank must be between 1 and %d", maxHighlights)
			case ranks[r]:
				return v, invalid("highlight ranks must be unique")
			}
			ranks[r] = true
			it.rank = &r
		}
		v.items = append(v.items, it)
	}
	return v, nil
}

/* ------------------------------ resolution ------------------------------- */

// resolveItems applies the contract's content rules to every requested item.
// Stored items absent from the request are dropped by omission.
//
// When the packet is limited to a role, a live win linked to any other role,
// or to none, is dropped whatever the client sent, as the builder does when
// the filter changes. Keeping it as an excluded row would still count its
// edits as drift. A deleted win has no current role, so it follows the usual
// saved copy rules.
func resolveItems(v validWrite, stored []Item, cur CurrentSources) ([]Item, error) {
	previous := make(map[itemKey]Item, len(stored))
	for _, it := range stored {
		previous[it.key()] = it
	}

	items := make([]Item, 0, len(v.items))
	for _, req := range v.items {
		prev, had := previous[req.key]
		it := Item{
			SourceType:    req.key.sourceType,
			SourceID:      req.key.sourceID,
			Included:      req.included,
			HighlightRank: req.rank,
			Note:          req.note,
		}
		exists := it.loadCurrent(cur)
		if exists && it.SourceType == TypeWin && v.roleID != nil && cur.WinRoles[it.SourceID] != *v.roleID {
			continue
		}

		switch {
		case !had && !exists:
			return nil, invalid(errItemsNotFound)
		case !had:
			it.ID = uuid.New()
		case exists && v.refresh:
			it.ID = prev.ID
		case exists:
			it.ID = prev.ID
			it.Win, it.Cert, it.Skill = prev.Win, prev.Cert, prev.Skill
		case req.included:
			// Source deleted but still wanted: keep the saved copy, even on refresh.
			it.ID = prev.ID
			it.Win, it.Cert, it.Skill = prev.Win, prev.Cert, prev.Skill
		default:
			// Source deleted and unticked: gone for good.
			continue
		}
		items = append(items, it)
	}

	// A skill counts only when one of its evidence references is an included
	// win or certification in this same packet. Otherwise it is unticked, as
	// the builder does, rather than rejected.
	included := make(map[itemKey]bool, len(items))
	for _, it := range items {
		if it.Included && it.SourceType != TypeSkill {
			included[it.key()] = true
		}
	}
	for i := range items {
		it := &items[i]
		if it.SourceType != TypeSkill || !it.Included {
			continue
		}
		ok := false
		for _, e := range it.Skill.Evidence {
			if included[itemKey{e.SourceType, e.SourceID}] {
				ok = true
				break
			}
		}
		it.Included = ok
	}
	return items, nil
}

// loadCurrent fills the item's content from the live source and reports
// whether the source exists for this user.
func (it *Item) loadCurrent(cur CurrentSources) bool {
	switch it.SourceType {
	case TypeWin:
		if w, ok := cur.Wins[it.SourceID]; ok {
			it.Win = &w
			return true
		}
	case TypeCertification:
		if c, ok := cur.Certs[it.SourceID]; ok {
			it.Cert = &c
			return true
		}
	case TypeSkill:
		if sk, ok := cur.Skills[it.SourceID]; ok {
			it.Skill = &sk
			return true
		}
	}
	return false
}

/* --------------------------------- links --------------------------------- */

func (s *Service) ListLinks(ctx context.Context, userID, packetID uuid.UUID) ([]LinkResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()

	if err := s.requirePacket(ctx, userID, packetID); err != nil {
		return nil, err
	}
	links, err := s.repo.ListLinks(ctx, userID, packetID)
	if err != nil {
		return nil, fmt.Errorf("listing share links: %w", err)
	}
	now := s.now()
	out := make([]LinkResponse, 0, len(links))
	for _, l := range links {
		out = append(out, toLinkResponse(l, now))
	}
	return out, nil
}

func (s *Service) CreateLink(ctx context.Context, userID, packetID uuid.UUID, label string, days int) (CreatedLink, error) {
	ctx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()

	if err := s.requirePacket(ctx, userID, packetID); err != nil {
		return CreatedLink{}, err
	}
	label = strings.TrimSpace(label)
	if label == "" {
		return CreatedLink{}, invalid("label is required")
	}
	if runeLen(label) > maxLabelLen {
		return CreatedLink{}, invalid("label must be at most %d characters", maxLabelLen)
	}
	if !validExpiries[days] {
		return CreatedLink{}, invalid("expires_in_days must be 7, 30 or 90")
	}

	now := s.now()
	active, err := s.repo.CountActiveLinks(ctx, userID, packetID, now)
	if err != nil {
		return CreatedLink{}, fmt.Errorf("counting active links: %w", err)
	}
	if active >= maxActiveLinks {
		return CreatedLink{}, invalid("a packet can have at most %d active links", maxActiveLinks)
	}

	token, hash, err := generateToken()
	if err != nil {
		return CreatedLink{}, err
	}
	l := &Link{
		ID:        uuid.New(),
		PacketID:  packetID,
		UserID:    userID,
		Label:     label,
		CreatedAt: now,
		ExpiresAt: now.Add(time.Duration(days) * 24 * time.Hour),
	}
	if err := s.repo.CreateLink(ctx, l, hash); err != nil {
		return CreatedLink{}, fmt.Errorf("creating share link: %w", err)
	}
	return CreatedLink{Link: toLinkResponse(*l, now), URL: shareURL(s.frontendURL, token)}, nil
}

func (s *Service) ExtendLink(ctx context.Context, userID, packetID, linkID uuid.UUID, days int) (LinkResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()

	l, err := s.repo.GetLink(ctx, userID, packetID, linkID)
	if err != nil {
		return LinkResponse{}, err
	}
	if !validExpiries[days] {
		return LinkResponse{}, invalid("expires_in_days must be 7, 30 or 90")
	}
	now := s.now()
	if linkStatus(l, now) != LinkActive {
		return LinkResponse{}, invalid("only active links can be extended")
	}
	expires := now.Add(time.Duration(days) * 24 * time.Hour)
	if !expires.After(l.ExpiresAt) {
		return LinkResponse{}, invalid("the new expiry must be later than the current one")
	}
	updated, err := s.repo.SetLinkExpiry(ctx, userID, packetID, linkID, expires)
	if err != nil {
		return LinkResponse{}, err
	}
	return toLinkResponse(updated, now), nil
}

func (s *Service) RevokeLink(ctx context.Context, userID, packetID, linkID uuid.UUID) (LinkResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()

	now := s.now()
	l, err := s.repo.RevokeLink(ctx, userID, packetID, linkID, now)
	if err != nil {
		return LinkResponse{}, err
	}
	return toLinkResponse(l, now), nil
}

func (s *Service) requirePacket(ctx context.Context, userID, packetID uuid.UUID) error {
	ok, err := s.repo.PacketExists(ctx, userID, packetID)
	if err != nil {
		return fmt.Errorf("checking packet: %w", err)
	}
	if !ok {
		return ErrNotFound
	}
	return nil
}

/* --------------------------------- viewer -------------------------------- */

// lookupShared always hashes and queries, whatever the token looks like, so
// malformed, unknown, expired and revoked tokens cost about the same.
func (s *Service) lookupShared(ctx context.Context, token string) (SharedLink, bool, error) {
	now := s.now()
	l, err := s.repo.FindLinkByHash(ctx, hashToken(token), now)
	if errors.Is(err, ErrNotFound) {
		return SharedLink{}, false, nil
	}
	if err != nil {
		return SharedLink{}, false, fmt.Errorf("looking up share link: %w", err)
	}
	if l.RevokedAt != nil || !l.ExpiresAt.After(now) {
		return SharedLink{}, false, nil
	}
	return l, true, nil
}

// View returns the shared document, or ErrUnavailable for every failure.
// originAllowed is false when the request came from a custom domain.
func (s *Service) View(ctx context.Context, token string, originAllowed bool) (SharedPacket, error) {
	ctx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()

	l, ok, err := s.lookupShared(ctx, token)
	if err != nil {
		return SharedPacket{}, err
	}
	if !ok || !originAllowed {
		return SharedPacket{}, ErrUnavailable
	}
	return SharedPacket{Document: l.Document, ExpiresAt: l.ExpiresAt.UTC()}, nil
}

// RecordOpen counts an open on an active link unless the reader is the owner.
// viewerID is nil for anonymous readers. Nothing about the reader is stored.
func (s *Service) RecordOpen(ctx context.Context, token string, viewerID *uuid.UUID, originAllowed bool) error {
	ctx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()

	l, ok, err := s.lookupShared(ctx, token)
	if err != nil {
		return err
	}
	if !ok || !originAllowed {
		return nil
	}
	if viewerID != nil && *viewerID == l.OwnerID {
		return nil
	}
	if err := s.repo.RecordOpen(ctx, l.LinkID, s.now()); err != nil {
		return fmt.Errorf("recording share link open: %w", err)
	}
	return nil
}
