package packet

import (
	"sort"
	"strings"

	"github.com/google/uuid"

	"github.com/trackmycareer/app/pkg/types"
)

// The section mapping and ordering below mirror
// app/frontend/src/pages/packets/templates.ts. The builder previews with those
// rules, so the stored snapshot must come out identical.

type bragSection struct {
	key        string
	title      string
	categories []string
}

var bragSections = []bragSection{
	{"projects", "Projects and delivery", []string{"shipped_feature", "project"}},
	{"collaboration", "Collaboration and leadership", []string{"leadership_moment"}},
	{"recognition", "Recognition and feedback", []string{"positive_feedback"}},
	{"improving", "Improving how we work", []string{"process_improvement", "cost_saving"}},
	{"writing", "Writing, talks and community", []string{"publication", "membership"}},
}

const (
	otherKey   = "other"
	otherTitle = "Other work"
	allKey     = "all"
	allTitle   = "All work"
)

// compareWins orders by occurred_on descending, then by source id ascending.
func compareWins(a, b Item) int {
	ad, bd := a.Win.OccurredOn.String(), b.Win.OccurredOn.String()
	if ad != bd {
		if ad < bd {
			return 1
		}
		return -1
	}
	return strings.Compare(a.SourceID.String(), b.SourceID.String())
}

// compareCerts puts dated certifications first (newest first), then undated
// ones by name, with the source id as the final tie break.
func compareCerts(a, b Item) int {
	ad, bd := a.Cert.EarnedDate, b.Cert.EarnedDate
	switch {
	case ad != nil && bd != nil && ad.String() != bd.String():
		if ad.String() < bd.String() {
			return 1
		}
		return -1
	case ad != nil && bd == nil:
		return -1
	case ad == nil && bd != nil:
		return 1
	case ad == nil && bd == nil && a.Cert.Name != b.Cert.Name:
		return strings.Compare(a.Cert.Name, b.Cert.Name)
	}
	return strings.Compare(a.SourceID.String(), b.SourceID.String())
}

func compareSkills(a, b Item) int {
	if c := strings.Compare(a.Skill.Name, b.Skill.Name); c != 0 {
		return c
	}
	return strings.Compare(a.SourceID.String(), b.SourceID.String())
}

func sortItems(items []Item, cmp func(a, b Item) int) {
	sort.SliceStable(items, func(i, j int) bool { return cmp(items[i], items[j]) < 0 })
}

func toDocumentItem(it Item) DocumentItem {
	tags := make([]string, 0, len(it.Win.Tags))
	for _, t := range it.Win.Tags {
		tags = append(tags, t.Name)
	}
	sort.Strings(tags)
	return DocumentItem{
		ID:          it.ID,
		Title:       it.Win.Title,
		Description: it.Win.Description,
		OccurredOn:  it.Win.OccurredOn,
		Category:    it.Win.Category,
		Tags:        tags,
		Note:        it.Note,
	}
}

// documentInput is everything buildDocument needs. Items must already be
// resolved (content set, ineligible skills unticked).
type documentInput struct {
	Title         string
	SenderName    string
	PeriodStart   types.Date
	PeriodEnd     types.Date
	Template      string
	TagSectionIDs []uuid.UUID
	TagNames      map[uuid.UUID]string
	Intro         string
	Goals         string
	UpdatedOn     *types.Date
	Items         []Item
}

// buildDocument renders the snapshot from resolved items. It is a pure
// function so the allow list and ordering rules can be tested without a
// database.
func buildDocument(in documentInput) Document {
	var wins, certs, skills []Item
	for _, it := range in.Items {
		if !it.Included {
			continue
		}
		switch it.SourceType {
		case TypeWin:
			wins = append(wins, it)
		case TypeCertification:
			certs = append(certs, it)
		case TypeSkill:
			skills = append(skills, it)
		}
	}
	sortItems(wins, compareWins)
	sortItems(certs, compareCerts)
	sortItems(skills, compareSkills)

	doc := Document{
		Title:          in.Title,
		SenderName:     in.SenderName,
		PeriodStart:    in.PeriodStart,
		PeriodEnd:      in.PeriodEnd,
		Template:       in.Template,
		Intro:          in.Intro,
		Goals:          in.Goals,
		UpdatedOn:      in.UpdatedOn,
		Highlights:     []DocumentItem{},
		Sections:       groupSections(in, wins),
		Certifications: make([]DocumentCert, 0, len(certs)),
		Skills:         []DocumentSkill{},
	}

	ranked := make([]Item, 0, maxHighlights)
	for _, w := range wins {
		if w.HighlightRank != nil {
			ranked = append(ranked, w)
		}
	}
	sort.SliceStable(ranked, func(i, j int) bool { return *ranked[i].HighlightRank < *ranked[j].HighlightRank })
	for _, w := range ranked {
		doc.Highlights = append(doc.Highlights, toDocumentItem(w))
	}

	for _, c := range certs {
		doc.Certifications = append(doc.Certifications, DocumentCert{
			ID:         c.ID,
			Name:       c.Cert.Name,
			Provider:   c.Cert.Provider,
			Status:     c.Cert.Status,
			EarnedDate: c.Cert.EarnedDate,
		})
	}

	for _, s := range skills {
		evidence := skillEvidenceTitles(s, wins, certs)
		if len(evidence) == 0 {
			continue
		}
		doc.Skills = append(doc.Skills, DocumentSkill{ID: s.ID, Name: s.Skill.Name, Evidence: evidence})
	}

	return doc
}

func groupSections(in documentInput, sortedWins []Item) []DocumentSection {
	sections := []DocumentSection{}
	if len(sortedWins) == 0 {
		return sections
	}

	if in.Template == TemplateChronological {
		items := make([]DocumentItem, 0, len(sortedWins))
		for _, w := range sortedWins {
			items = append(items, toDocumentItem(w))
		}
		return append(sections, DocumentSection{Key: allKey, Title: allTitle, Items: items})
	}

	var groups []DocumentSection
	if in.Template == TemplateByTag {
		for _, id := range in.TagSectionIDs {
			groups = append(groups, DocumentSection{Key: "tag:" + id.String(), Title: in.TagNames[id]})
		}
	} else {
		for _, s := range bragSections {
			groups = append(groups, DocumentSection{Key: s.key, Title: s.title})
		}
	}
	other := DocumentSection{Key: otherKey, Title: otherTitle}

	for _, w := range sortedWins {
		var idx int
		if in.Template == TemplateByTag {
			idx = tagSectionIndex(in.TagSectionIDs, w.Win.Tags)
		} else {
			idx = bragSectionIndex(w.Win.Category)
		}
		if idx >= 0 {
			groups[idx].Items = append(groups[idx].Items, toDocumentItem(w))
		} else {
			other.Items = append(other.Items, toDocumentItem(w))
		}
	}

	for _, g := range append(groups, other) {
		if len(g.Items) > 0 {
			sections = append(sections, g)
		}
	}
	return sections
}

func bragSectionIndex(category string) int {
	for i, s := range bragSections {
		for _, c := range s.categories {
			if c == category {
				return i
			}
		}
	}
	return -1
}

// tagSectionIndex returns the first chosen section the win carries a tag for.
func tagSectionIndex(sectionIDs []uuid.UUID, tags []TagRef) int {
	carried := make(map[uuid.UUID]bool, len(tags))
	for _, t := range tags {
		carried[t.ID] = true
	}
	for i, id := range sectionIDs {
		if carried[id] {
			return i
		}
	}
	return -1
}

// skillEvidenceTitles lists the titles of included wins, then the names of
// included certifications, that the skill references, in document order.
func skillEvidenceTitles(skill Item, sortedWins, sortedCerts []Item) []string {
	refs := make(map[itemKey]bool, len(skill.Skill.Evidence))
	for _, e := range skill.Skill.Evidence {
		refs[itemKey{e.SourceType, e.SourceID}] = true
	}
	titles := []string{}
	for _, w := range sortedWins {
		if refs[w.key()] {
			titles = append(titles, w.Win.Title)
		}
	}
	for _, c := range sortedCerts {
		if refs[c.key()] {
			titles = append(titles, c.Cert.Name)
		}
	}
	return titles
}

/* --------------------------------- drift --------------------------------- */

// sameWin mirrors the builder: a null description equals an empty one and tags
// compare as a sorted set of id=name pairs.
func sameWin(a, b WinContent) bool {
	return a.Title == b.Title &&
		derefString(a.Description) == derefString(b.Description) &&
		a.OccurredOn.String() == b.OccurredOn.String() &&
		a.Category == b.Category &&
		tagSignature(a.Tags) == tagSignature(b.Tags)
}

func sameCert(a, b CertContent) bool {
	return a.Name == b.Name && a.Provider == b.Provider && a.Status == b.Status &&
		dateString(a.EarnedDate) == dateString(b.EarnedDate)
}

// sameSkill compares the name only, as the builder does. Evidence changes do
// not flag a skill as edited.
func sameSkill(a, b SkillContent) bool {
	return a.Name == b.Name
}

func tagSignature(tags []TagRef) string {
	parts := make([]string, 0, len(tags))
	for _, t := range tags {
		parts = append(parts, t.ID.String()+"="+t.Name)
	}
	sort.Strings(parts)
	return strings.Join(parts, ",")
}

func derefString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func dateString(d *types.Date) string {
	if d == nil {
		return ""
	}
	return d.String()
}

// sourceStatus compares a stored item with the live source.
func sourceStatus(it Item, cur CurrentSources) string {
	switch it.SourceType {
	case TypeWin:
		live, ok := cur.Wins[it.SourceID]
		if !ok {
			return StatusDeleted
		}
		if !sameWin(*it.Win, live) {
			return StatusEdited
		}
	case TypeCertification:
		live, ok := cur.Certs[it.SourceID]
		if !ok {
			return StatusDeleted
		}
		if !sameCert(*it.Cert, live) {
			return StatusEdited
		}
	case TypeSkill:
		live, ok := cur.Skills[it.SourceID]
		if !ok {
			return StatusDeleted
		}
		if !sameSkill(*it.Skill, live) {
			return StatusEdited
		}
	}
	return StatusCurrent
}

// computeDrift counts edited items (included or not) and deleted included
// items. Added wins are counted by the repository and passed in.
func computeDrift(items []Item, cur CurrentSources, added int) (Drift, map[uuid.UUID]string) {
	d := Drift{Added: added}
	statuses := make(map[uuid.UUID]string, len(items))
	for _, it := range items {
		st := sourceStatus(it, cur)
		statuses[it.ID] = st
		switch {
		case st == StatusEdited:
			d.Edited++
		case st == StatusDeleted && it.Included:
			d.Deleted++
		}
	}
	return d, statuses
}

func itemCount(items []Item) int {
	n := 0
	for _, it := range items {
		if it.Included {
			n++
		}
	}
	return n
}
