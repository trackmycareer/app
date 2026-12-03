package packet

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// fixedID returns a deterministic UUID so ordering ties are predictable.
func fixedID(n byte) uuid.UUID {
	var u uuid.UUID
	u[15] = n
	return u
}

func winItem(n byte, title, occurred, category string, tags ...TagRef) Item {
	if tags == nil {
		tags = []TagRef{}
	}
	return Item{
		ID: uuid.New(), SourceType: TypeWin, SourceID: fixedID(n), Included: true,
		Win: &WinContent{Title: title, OccurredOn: date(occurred), Category: category, Tags: tags},
	}
}

func certItem(n byte, name, earned string) Item {
	c := &CertContent{Name: name, Provider: "P", Status: "passed"}
	if earned != "" {
		c.EarnedDate = ptr(date(earned))
	} else {
		c.Status = "planning"
	}
	return Item{ID: uuid.New(), SourceType: TypeCertification, SourceID: fixedID(n), Included: true, Cert: c}
}

func sectionSummary(doc Document) string {
	var parts []string
	for _, s := range doc.Sections {
		var titles []string
		for _, it := range s.Items {
			titles = append(titles, it.Title)
		}
		parts = append(parts, s.Key+"="+strings.Join(titles, ","))
	}
	return strings.Join(parts, " | ")
}

func TestBuildDocumentSections(t *testing.T) {
	tagX := TagRef{ID: fixedID(200), Name: "x"}
	tagY := TagRef{ID: fixedID(201), Name: "y"}
	items := []Item{
		winItem(1, "Shipped", "2026-05-01", "shipped_feature", tagY),
		winItem(2, "Project", "2026-06-01", "project", tagX, tagY),
		winItem(3, "Led", "2026-05-01", "leadership_moment"),
		winItem(4, "Praise", "2026-04-01", "positive_feedback"),
		winItem(5, "Saved", "2026-04-02", "cost_saving"),
		winItem(6, "Talk", "2026-04-03", "publication"),
		winItem(7, "Misc", "2026-04-04", "general"),
		winItem(8, "Unknown category", "2026-04-05", "something_new"),
	}
	excluded := winItem(9, "Excluded", "2026-07-01", "project")
	excluded.Included = false
	items = append(items, excluded)

	tests := []struct {
		name     string
		template string
		tagIDs   []uuid.UUID
		want     string
	}{
		{
			name:     "brag doc maps categories in fixed order",
			template: TemplateBragDoc,
			want: "projects=Project,Shipped | collaboration=Led | recognition=Praise | " +
				"improving=Saved | writing=Talk | other=Unknown category,Misc",
		},
		{
			name:     "by tag uses first chosen tag, other last",
			template: TemplateByTag,
			tagIDs:   []uuid.UUID{tagY.ID, tagX.ID},
			want: "tag:" + tagY.ID.String() + "=Project,Shipped | " +
				"other=Led,Unknown category,Misc,Talk,Saved,Praise",
		},
		{
			name:     "by tag omits empty chosen sections",
			template: TemplateByTag,
			tagIDs:   []uuid.UUID{fixedID(250), tagX.ID},
			want: "tag:" + tagX.ID.String() + "=Project | " +
				"other=Shipped,Led,Unknown category,Misc,Talk,Saved,Praise",
		},
		{
			name:     "chronological is one section, newest first, id breaks ties",
			template: TemplateChronological,
			want:     "all=Project,Shipped,Led,Unknown category,Misc,Talk,Saved,Praise",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			doc := buildDocument(documentInput{
				Title: "T", Template: tc.template, TagSectionIDs: tc.tagIDs,
				TagNames: map[uuid.UUID]string{tagX.ID: "x", tagY.ID: "y"}, Items: items,
			})
			if got := sectionSummary(doc); got != tc.want {
				t.Fatalf("sections\n got: %s\nwant: %s", got, tc.want)
			}
		})
	}
}

func TestBuildDocumentEmpty(t *testing.T) {
	for _, tpl := range []string{TemplateBragDoc, TemplateByTag, TemplateChronological} {
		doc := buildDocument(documentInput{Template: tpl})
		b, _ := json.Marshal(doc)
		for _, key := range []string{`"highlights":[]`, `"sections":[]`, `"certifications":[]`, `"skills":[]`} {
			if !strings.Contains(string(b), key) {
				t.Fatalf("%s: %s missing from %s", tpl, key, b)
			}
		}
	}
}

func TestBuildDocumentOrderingAndEvidence(t *testing.T) {
	w1 := winItem(1, "Older", "2026-04-01", "project", TagRef{ID: fixedID(9), Name: "b"}, TagRef{ID: fixedID(8), Name: "a"})
	w2 := winItem(2, "Newer", "2026-06-01", "project")
	w3 := winItem(3, "Excluded", "2026-05-01", "project")
	w3.Included = false
	w1.HighlightRank, w2.HighlightRank = ptr(2), ptr(1)

	c1 := certItem(10, "Zed", "")
	c2 := certItem(11, "Alpha", "")
	c3 := certItem(12, "Dated old", "2025-01-01")
	c4 := certItem(13, "Dated new", "2026-01-01")

	skill := func(n byte, name string, ev ...Item) Item {
		refs := []EvidenceRef{}
		for _, e := range ev {
			refs = append(refs, EvidenceRef{SourceType: e.SourceType, SourceID: e.SourceID})
		}
		return Item{ID: uuid.New(), SourceType: TypeSkill, SourceID: fixedID(n), Included: true, Skill: &SkillContent{Name: name, Evidence: refs}}
	}
	sGo := skill(20, "Go", c3, w1, w3, w2)
	sOnlyExcluded := skill(21, "Rust", w3)

	doc := buildDocument(documentInput{
		Template: TemplateBragDoc,
		Items:    []Item{c1, sGo, w1, c2, w3, c4, sOnlyExcluded, w2, c3},
	})

	var hl []string
	for _, h := range doc.Highlights {
		hl = append(hl, h.Title)
	}
	if strings.Join(hl, ",") != "Newer,Older" {
		t.Fatalf("highlights by rank: %v", hl)
	}

	var certs []string
	for _, c := range doc.Certifications {
		certs = append(certs, c.Name)
	}
	if got := strings.Join(certs, ","); got != "Dated new,Dated old,Alpha,Zed" {
		t.Fatalf("certifications: %s", got)
	}

	if len(doc.Skills) != 1 || doc.Skills[0].Name != "Go" {
		t.Fatalf("skills: %+v", doc.Skills)
	}
	if got := strings.Join(doc.Skills[0].Evidence, ","); got != "Newer,Older,Dated old" {
		t.Fatalf("evidence must list only included items in document order, got %s", got)
	}

	tags := doc.Sections[0].Items[1].Tags
	if !sort.StringsAreSorted(tags) || strings.Join(tags, ",") != "a,b" {
		t.Fatalf("tags not sorted: %v", tags)
	}
}

// collectKeys walks decoded JSON and records every object key, with array
// elements folded into their parent path.
func collectKeys(v any, path string, out map[string]bool) {
	switch x := v.(type) {
	case map[string]any:
		for k, child := range x {
			p := k
			if path != "" {
				p = path + "." + k
			}
			out[p] = true
			collectKeys(child, p, out)
		}
	case []any:
		for _, child := range x {
			collectKeys(child, path+"[]", out)
		}
	}
}

func keySet(t *testing.T, v any) map[string]bool {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var decoded any
	if err := json.Unmarshal(b, &decoded); err != nil {
		t.Fatal(err)
	}
	out := map[string]bool{}
	collectKeys(decoded, "", out)
	return out
}

var documentKeys = []string{
	"title", "sender_name", "period_start", "period_end", "template", "intro", "goals", "updated_on",
	"highlights", "highlights[].id", "highlights[].title", "highlights[].description",
	"highlights[].occurred_on", "highlights[].category", "highlights[].tags", "highlights[].note",
	"sections", "sections[].key", "sections[].title", "sections[].items",
	"sections[].items[].id", "sections[].items[].title", "sections[].items[].description",
	"sections[].items[].occurred_on", "sections[].items[].category", "sections[].items[].tags",
	"sections[].items[].note",
	"certifications", "certifications[].id", "certifications[].name", "certifications[].provider",
	"certifications[].status", "certifications[].earned_date",
	"skills", "skills[].id", "skills[].name", "skills[].evidence",
}

// TestViewerResponseAllowList asserts the public viewer JSON has exactly the
// allow-listed keys, and that values only the owner holds never appear in it.
func TestViewerResponseAllowList(t *testing.T) {
	f := newFixture(t)
	created := f.create(t)
	link, err := f.svc.CreateLink(context.Background(), f.owner, created.ID, "Sam, manager", 30)
	if err != nil {
		t.Fatal(err)
	}
	shared, err := f.svc.View(context.Background(), tokenFromURL(t, link.URL), true)
	if err != nil {
		t.Fatal(err)
	}

	want := map[string]bool{"expires_at": true, "document": true}
	for _, k := range documentKeys {
		want["document."+k] = true
	}
	got := keySet(t, shared)
	for k := range got {
		if !want[k] {
			t.Errorf("viewer response has key %q outside the allow list", k)
		}
	}
	for k := range want {
		if !got[k] {
			t.Errorf("viewer response is missing allow-listed key %q", k)
		}
	}

	b, _ := json.Marshal(shared)
	body := string(b)
	forbidden := []string{
		f.winA.String(), f.cert.String(), f.skill.String(), f.tagA.String(), created.ID.String(),
		link.Link.ID.String(), f.owner.String(), "Sam, manager",
		"study_notes", "study_progress", "credential_url", "expiry_date", "cost", "currency",
		"proficiency", "email", "compensation", "salary", "avatar", "username", "colour",
	}
	for _, s := range forbidden {
		if strings.Contains(body, s) {
			t.Errorf("viewer response contains %q", s)
		}
	}
}

// TestDocumentTypesHaveNoForbiddenFields guards the structs themselves, so a
// field added later (say, study notes on CertContent) fails the build of trust.
func TestDocumentTypesHaveNoForbiddenFields(t *testing.T) {
	forbidden := []string{
		"study_notes", "study_progress", "notes", "cost", "currency", "credential_url",
		"expiry_date", "proficiency", "email", "compensation", "job", "job_id", "avatar_url",
	}
	samples := map[string]any{
		"WinContent":   WinContent{Tags: []TagRef{{}}},
		"CertContent":  CertContent{},
		"SkillContent": SkillContent{Evidence: []EvidenceRef{{}}},
		"Document": Document{
			Highlights: []DocumentItem{{}}, Sections: []DocumentSection{{Items: []DocumentItem{{}}}},
			Certifications: []DocumentCert{{}}, Skills: []DocumentSkill{{}},
		},
	}
	for name, v := range samples {
		for key := range keySet(t, v) {
			leaf := key[strings.LastIndex(key, ".")+1:]
			for _, bad := range forbidden {
				if leaf == bad {
					t.Errorf("%s exposes forbidden field %q", name, key)
				}
			}
		}
	}
}
