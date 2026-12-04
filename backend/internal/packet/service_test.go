package packet

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/trackmycareer/app/pkg/types"
)

const testFrontendURL = "https://app.trackmy.career"

func date(s string) types.Date {
	d, err := types.ParseDate(s)
	if err != nil {
		panic(err)
	}
	return d
}

func ptr[T any](v T) *T { return &v }

type fixture struct {
	repo    *fakeRepo
	svc     *Service
	now     time.Time
	owner   uuid.UUID
	other   uuid.UUID
	tagA    uuid.UUID
	winA    uuid.UUID // shipped_feature, 2026-05-01, tag A
	winB    uuid.UUID // general, 2026-06-01
	cert    uuid.UUID
	skill   uuid.UUID // evidence: winA
	otherWn uuid.UUID // belongs to other user
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{
		repo:    newFakeRepo(),
		now:     time.Date(2026, 11, 9, 10, 0, 0, 0, time.UTC),
		owner:   uuid.New(),
		other:   uuid.New(),
		tagA:    uuid.New(),
		winA:    uuid.New(),
		winB:    uuid.New(),
		cert:    uuid.New(),
		skill:   uuid.New(),
		otherWn: uuid.New(),
	}
	f.svc = NewService(f.repo, testFrontendURL)
	f.svc.now = func() time.Time { return f.now }

	f.repo.users[f.owner] = "Alex Morgan"
	f.repo.users[f.other] = "Sam Other"
	f.repo.tags[f.tagA] = ownedTag{owner: f.owner, name: "payments"}
	f.repo.wins[f.winA] = ownedWin{owner: f.owner, win: WinContent{
		Title: "Payments migration", Description: ptr("Moved merchants"), OccurredOn: date("2026-05-01"),
		Category: "shipped_feature", Tags: []TagRef{{ID: f.tagA, Name: "payments"}},
	}}
	f.repo.wins[f.winB] = ownedWin{owner: f.owner, win: WinContent{
		Title: "Ran the guild", OccurredOn: date("2026-06-01"), Category: "general", Tags: []TagRef{},
	}}
	f.repo.certs[f.cert] = ownedCert{owner: f.owner, cert: CertContent{
		Name: "AWS SAA", Provider: "Amazon", Status: "passed", EarnedDate: ptr(date("2026-05-02")),
	}}
	f.repo.skills[f.skill] = ownedSkill{owner: f.owner, skill: SkillContent{
		Name: "Go", Evidence: []EvidenceRef{{SourceType: TypeWin, SourceID: f.winA}},
	}}
	f.repo.wins[f.otherWn] = ownedWin{owner: f.other, win: WinContent{
		Title: "Someone else's secret", OccurredOn: date("2026-05-01"), Category: "general", Tags: []TagRef{},
	}}
	return f
}

func (f *fixture) write() WriteRequest {
	return WriteRequest{
		Title:        "H2 2026 self review",
		PeriodPreset: "custom",
		PeriodStart:  "2026-04-01",
		PeriodEnd:    "2026-09-30",
		Template:     TemplateBragDoc,
		Items: []WriteItem{
			{SourceType: TypeWin, SourceID: f.winA.String(), Included: true, HighlightRank: ptr(1), Note: ptr("  First project I led  ")},
			{SourceType: TypeWin, SourceID: f.winB.String(), Included: true},
			{SourceType: TypeCertification, SourceID: f.cert.String(), Included: true},
			{SourceType: TypeSkill, SourceID: f.skill.String(), Included: true},
		},
	}
}

func (f *fixture) create(t *testing.T) Detail {
	t.Helper()
	d, err := f.svc.Create(context.Background(), f.owner, f.write())
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	return d
}

func isValidation(err error) bool {
	var ve *ValidationError
	return errors.As(err, &ve)
}

func TestValidateWrite(t *testing.T) {
	f := newFixture(t)
	long := func(n int) string { return strings.Repeat("é", n) }

	tests := []struct {
		name    string
		mutate  func(*WriteRequest)
		wantErr string
	}{
		{"valid", func(*WriteRequest) {}, ""},
		{"title blank after trim", func(r *WriteRequest) { r.Title = "   " }, "title is required"},
		{"title 120 multibyte runes ok", func(r *WriteRequest) { r.Title = long(120) }, ""},
		{"title 121 runes", func(r *WriteRequest) { r.Title = long(121) }, "title must be at most"},
		{"start not a date", func(r *WriteRequest) { r.PeriodStart = "2026-13-01" }, "start date"},
		{"end missing", func(r *WriteRequest) { r.PeriodEnd = "" }, "end date"},
		{"end before start", func(r *WriteRequest) { r.PeriodEnd = "2026-03-31" }, "on or after"},
		{"same day ok", func(r *WriteRequest) { r.PeriodEnd = r.PeriodStart }, ""},
		{"exactly 24 months ok", func(r *WriteRequest) { r.PeriodStart, r.PeriodEnd = "2024-01-15", "2026-01-15" }, ""},
		{"24 months plus a day", func(r *WriteRequest) { r.PeriodStart, r.PeriodEnd = "2024-01-15", "2026-01-16" }, "24 months"},
		{"leap day clamps like the client", func(r *WriteRequest) { r.PeriodStart, r.PeriodEnd = "2024-02-29", "2026-02-28" }, ""},
		{"leap day no overflow", func(r *WriteRequest) { r.PeriodStart, r.PeriodEnd = "2024-02-29", "2026-03-01" }, "24 months"},
		{"bad preset", func(r *WriteRequest) { r.PeriodPreset = "forever" }, "period_preset"},
		{"bad template", func(r *WriteRequest) { r.Template = "timeline" }, "template"},
		{"intro 4000 ok", func(r *WriteRequest) { r.Intro = long(4000) }, ""},
		{"intro 4001", func(r *WriteRequest) { r.Intro = long(4001) }, "intro"},
		{"goals 4001", func(r *WriteRequest) { r.Goals = long(4001) }, "goals"},
		{"note 501", func(r *WriteRequest) { r.Items[0].Note = ptr(long(501)) }, "notes"},
		{"note 500 ok", func(r *WriteRequest) { r.Items[0].Note = ptr(long(500)) }, ""},
		{"note on cert ignored", func(r *WriteRequest) { r.Items[2].Note = ptr(long(900)) }, ""},
		{"highlight on cert", func(r *WriteRequest) { r.Items[2].HighlightRank = ptr(2) }, "only wins"},
		{"highlight on excluded win", func(r *WriteRequest) { r.Items[1].Included = false; r.Items[1].HighlightRank = ptr(2) }, "only included"},
		{"rank 0", func(r *WriteRequest) { r.Items[0].HighlightRank = ptr(0) }, "between 1 and 5"},
		{"rank 6", func(r *WriteRequest) { r.Items[0].HighlightRank = ptr(6) }, "between 1 and 5"},
		{"duplicate rank", func(r *WriteRequest) { r.Items[1].HighlightRank = ptr(1) }, "unique"},
		{"duplicate item", func(r *WriteRequest) { r.Items = append(r.Items, r.Items[1]) }, "must not repeat"},
		{"bad source type", func(r *WriteRequest) { r.Items[0].SourceType = "job" }, "source_type"},
		{"bad source id", func(r *WriteRequest) { r.Items[0].SourceID = "nope" }, errItemsNotFound},
		{"too many items", func(r *WriteRequest) {
			r.Items = nil
			for i := 0; i <= maxItems; i++ {
				r.Items = append(r.Items, WriteItem{SourceType: TypeWin, SourceID: uuid.NewString()})
			}
		}, "at most 2000"},
		{"duplicate tag sections", func(r *WriteRequest) {
			r.Template = TemplateByTag
			r.TagSectionIDs = []string{f.tagA.String(), f.tagA.String()}
		}, "must not repeat"},
		{"too many tag sections", func(r *WriteRequest) {
			r.Template = TemplateByTag
			for i := 0; i <= maxTagSections; i++ {
				r.TagSectionIDs = append(r.TagSectionIDs, uuid.NewString())
			}
		}, "at most 50"},
		{"tag sections ignored for brag doc", func(r *WriteRequest) { r.TagSectionIDs = []string{"not-a-uuid"} }, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := f.write()
			tc.mutate(&req)
			_, err := validateWrite(req)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !isValidation(err) || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("want validation error containing %q, got %v", tc.wantErr, err)
			}
		})
	}
}

func TestCreateRejectsUnknownAndForeignSourcesIdentically(t *testing.T) {
	f := newFixture(t)
	tests := []struct {
		name string
		item WriteItem
	}{
		{"unknown win", WriteItem{SourceType: TypeWin, SourceID: uuid.NewString(), Included: true}},
		{"another user's win", WriteItem{SourceType: TypeWin, SourceID: f.otherWn.String(), Included: true}},
		{"win id sent as a certification", WriteItem{SourceType: TypeCertification, SourceID: f.winA.String(), Included: true}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := f.write()
			req.Items = append(req.Items, tc.item)
			_, err := f.svc.Create(context.Background(), f.owner, req)
			if !isValidation(err) || err.Error() != errItemsNotFound {
				t.Fatalf("want %q, got %v", errItemsNotFound, err)
			}
		})
	}
}

func TestCreatePacketLimit(t *testing.T) {
	tests := []struct {
		name     string
		existing int
		other    int
		wantErr  bool
	}{
		{"no packets", 0, 0, false},
		{"one below the cap", maxPackets - 1, 0, false},
		{"at the cap", maxPackets, 0, true},
		{"over the cap", maxPackets + 5, 0, true},
		{"other user's packets do not count", 0, maxPackets, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			for i := 0; i < tc.existing; i++ {
				id := uuid.New()
				f.repo.packets[id] = Packet{ID: id, UserID: f.owner}
			}
			for i := 0; i < tc.other; i++ {
				id := uuid.New()
				f.repo.packets[id] = Packet{ID: id, UserID: f.other}
			}
			_, err := f.svc.Create(context.Background(), f.owner, f.write())
			if !tc.wantErr {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if !isValidation(err) || err.Error() != "you can have at most 100 packets" {
				t.Fatalf("want packet cap validation error, got %v", err)
			}
		})
	}
}

func TestCreateBuildsSnapshotFromServerData(t *testing.T) {
	f := newFixture(t)
	d := f.create(t)

	doc := d.Document
	if doc.SenderName != "Alex Morgan" || doc.UpdatedOn != nil {
		t.Fatalf("sender %q updated_on %v", doc.SenderName, doc.UpdatedOn)
	}
	if len(doc.Highlights) != 1 || doc.Highlights[0].Title != "Payments migration" {
		t.Fatalf("highlights: %+v", doc.Highlights)
	}
	if n := doc.Highlights[0].Note; n == nil || *n != "First project I led" {
		t.Fatalf("note not trimmed: %v", n)
	}
	if len(doc.Skills) != 1 || strings.Join(doc.Skills[0].Evidence, "|") != "Payments migration" {
		t.Fatalf("skills: %+v", doc.Skills)
	}
	if d.ItemCount != 4 {
		t.Fatalf("item_count = %d", d.ItemCount)
	}
	for _, it := range doc.Highlights {
		if it.ID == f.winA {
			t.Fatal("document leaks the source id instead of the packet item id")
		}
	}
}

func TestSkillWithoutIncludedEvidenceIsUnticked(t *testing.T) {
	f := newFixture(t)
	req := f.write()
	req.Items[0].Included = false // winA is the skill's only evidence
	req.Items[0].HighlightRank = nil
	d, err := f.svc.Create(context.Background(), f.owner, req)
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range d.Items {
		if it.SourceType == TypeSkill && it.Included {
			t.Fatal("skill with no included evidence should be stored unticked")
		}
	}
	if len(d.Document.Skills) != 0 {
		t.Fatalf("skill rendered: %+v", d.Document.Skills)
	}
	for _, s := range d.Document.Sections {
		for _, it := range s.Items {
			if it.Title == "Payments migration" {
				t.Fatal("excluded win rendered")
			}
		}
	}
}

func TestUpdateContentRules(t *testing.T) {
	tests := []struct {
		name        string
		refresh     bool
		deleteWin   bool
		includeWinA bool
		wantPresent bool
		wantTitle   string
	}{
		{"edited source, no refresh keeps saved copy", false, false, true, true, "Payments migration"},
		{"edited source, refresh takes current", true, false, true, true, "Payments migration v2"},
		{"deleted source, included keeps saved copy", false, true, true, true, "Payments migration"},
		{"deleted source, included keeps saved copy even on refresh", true, true, true, true, "Payments migration"},
		{"deleted source, excluded is dropped for good", false, true, false, false, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			created := f.create(t)

			w := f.repo.wins[f.winA]
			w.win.Title = "Payments migration v2"
			f.repo.wins[f.winA] = w
			if tc.deleteWin {
				delete(f.repo.wins, f.winA)
			}

			req := f.write()
			req.RefreshContent = tc.refresh
			req.Items[0].Included = tc.includeWinA
			if !tc.includeWinA {
				req.Items[0].HighlightRank = nil
			}
			d, err := f.svc.Update(context.Background(), f.owner, created.ID, req)
			if err != nil {
				t.Fatal(err)
			}
			var found *ItemResponse
			for i := range d.Items {
				if d.Items[i].SourceID == f.winA {
					found = &d.Items[i]
				}
			}
			if (found != nil) != tc.wantPresent {
				t.Fatalf("present = %v, want %v", found != nil, tc.wantPresent)
			}
			if found != nil && found.Win.Title != tc.wantTitle {
				t.Fatalf("title = %q, want %q", found.Win.Title, tc.wantTitle)
			}
			if tc.includeWinA && d.Document.Highlights[0].Title != tc.wantTitle {
				t.Fatalf("snapshot highlight = %q, want %q", d.Document.Highlights[0].Title, tc.wantTitle)
			}
			if d.Document.UpdatedOn == nil || d.Document.UpdatedOn.String() != "2026-11-09" {
				t.Fatalf("updated_on = %v", d.Document.UpdatedOn)
			}
		})
	}
}

func TestUpdateDropsAbsentItemsAndKeepsItemIDs(t *testing.T) {
	f := newFixture(t)
	created := f.create(t)
	before := map[uuid.UUID]uuid.UUID{}
	for _, it := range f.repo.items[created.ID] {
		before[it.SourceID] = it.ID
	}

	req := f.write()
	req.Items = req.Items[:3] // drop the skill
	if _, err := f.svc.Update(context.Background(), f.owner, created.ID, req); err != nil {
		t.Fatal(err)
	}
	for _, it := range f.repo.items[created.ID] {
		if it.SourceType == TypeSkill {
			t.Fatal("absent item was not removed")
		}
		if before[it.SourceID] != it.ID {
			t.Fatalf("item id changed for %s", it.SourceID)
		}
	}
}

func TestDrift(t *testing.T) {
	f := newFixture(t)
	created := f.create(t)
	if created.Drift != (Drift{}) {
		t.Fatalf("fresh packet drift = %+v", created.Drift)
	}

	w := f.repo.wins[f.winB]
	w.win.Description = ptr("") // null to empty is not an edit, as in the builder
	f.repo.wins[f.winB] = w
	a := f.repo.wins[f.winA]
	a.win.Title = "Renamed"
	f.repo.wins[f.winA] = a
	delete(f.repo.certs, f.cert)
	f.repo.wins[uuid.New()] = ownedWin{owner: f.owner, win: WinContent{Title: "New", OccurredOn: date("2026-07-01"), Category: "general"}}
	f.repo.wins[uuid.New()] = ownedWin{owner: f.owner, win: WinContent{Title: "Out of range", OccurredOn: date("2025-01-01"), Category: "general"}}

	d, err := f.svc.Get(context.Background(), f.owner, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if want := (Drift{Edited: 1, Added: 1, Deleted: 1}); d.Drift != want {
		t.Fatalf("drift = %+v, want %+v", d.Drift, want)
	}
	if d.DriftCount != 3 {
		t.Fatalf("drift_count = %d", d.DriftCount)
	}
}

func TestCrossUserAccessIsNotFound(t *testing.T) {
	f := newFixture(t)
	created := f.create(t)
	link, err := f.svc.CreateLink(context.Background(), f.owner, created.ID, "Sam", 30)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	id, linkID := created.ID, link.Link.ID

	tests := []struct {
		name string
		call func() error
	}{
		{"get", func() error { _, err := f.svc.Get(ctx, f.other, id); return err }},
		{"update", func() error { _, err := f.svc.Update(ctx, f.other, id, f.write()); return err }},
		{"delete", func() error { return f.svc.Delete(ctx, f.other, id) }},
		{"list links", func() error { _, err := f.svc.ListLinks(ctx, f.other, id); return err }},
		{"create link", func() error { _, err := f.svc.CreateLink(ctx, f.other, id, "x", 7); return err }},
		{"extend link", func() error { _, err := f.svc.ExtendLink(ctx, f.other, id, linkID, 90); return err }},
		{"revoke link", func() error { _, err := f.svc.RevokeLink(ctx, f.other, id, linkID); return err }},
		{"link under wrong packet", func() error { _, err := f.svc.RevokeLink(ctx, f.owner, uuid.New(), linkID); return err }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.call(); !errors.Is(err, ErrNotFound) {
				t.Fatalf("want ErrNotFound, got %v", err)
			}
		})
	}
	if _, err := f.svc.Get(ctx, f.owner, id); err != nil {
		t.Fatalf("owner lost access: %v", err)
	}
	if f.repo.links[linkID].RevokedAt != nil {
		t.Fatal("another user revoked the link")
	}
	if len(mustList(t, f.svc, f.other)) != 0 {
		t.Fatal("other user sees the packet in their list")
	}
}

func mustList(t *testing.T, s *Service, userID uuid.UUID) []Summary {
	t.Helper()
	out, err := s.List(context.Background(), userID)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestGenerateToken(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 200; i++ {
		token, hash, err := generateToken()
		if err != nil {
			t.Fatal(err)
		}
		raw, err := base64.RawURLEncoding.DecodeString(token)
		if err != nil || len(raw) < 16 {
			t.Fatalf("token %q is not >=128 bits of unpadded base64url", token)
		}
		if strings.ContainsAny(token, "+/=") {
			t.Fatalf("token %q is not URL safe", token)
		}
		sum := sha256.Sum256([]byte(token))
		if string(hash) != string(sum[:]) || string(hashToken(token)) != string(sum[:]) {
			t.Fatal("hash is not SHA-256 of the token")
		}
		if seen[token] {
			t.Fatal("duplicate token")
		}
		seen[token] = true
	}
}

func TestLinkStatus(t *testing.T) {
	now := time.Date(2026, 11, 9, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		name string
		link Link
		want string
	}{
		{"active", Link{ExpiresAt: now.Add(time.Hour)}, LinkActive},
		{"expires exactly now", Link{ExpiresAt: now}, LinkExpired},
		{"expired", Link{ExpiresAt: now.Add(-time.Hour)}, LinkExpired},
		{"revoked beats active", Link{ExpiresAt: now.Add(time.Hour), RevokedAt: &now}, LinkRevoked},
		{"revoked beats expired", Link{ExpiresAt: now.Add(-time.Hour), RevokedAt: &now}, LinkRevoked},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := linkStatus(tc.link, now); got != tc.want {
				t.Fatalf("got %s, want %s", got, tc.want)
			}
		})
	}
}

func tokenFromURL(t *testing.T, url string) string {
	t.Helper()
	prefix := testFrontendURL + "/shared/"
	if !strings.HasPrefix(url, prefix) {
		t.Fatalf("url %q not built from FRONTEND_URL", url)
	}
	return strings.TrimPrefix(url, prefix)
}

func TestCreateLink(t *testing.T) {
	f := newFixture(t)
	created := f.create(t)
	ctx := context.Background()

	tests := []struct {
		name    string
		label   string
		days    int
		wantErr string
	}{
		{"valid 7", "Sam, manager", 7, ""},
		{"valid 90", "Sam", 90, ""},
		{"blank label", "  ", 30, "label is required"},
		{"label 61", strings.Repeat("a", 61), 30, "at most 60"},
		{"label 60 ok", strings.Repeat("é", 60), 30, ""},
		{"zero days", "Sam", 0, "7, 30 or 90"},
		{"never", "Sam", -1, "7, 30 or 90"},
		{"14 days", "Sam", 14, "7, 30 or 90"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			out, err := f.svc.CreateLink(ctx, f.owner, created.ID, tc.label, tc.days)
			if tc.wantErr != "" {
				if !isValidation(err) || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("want %q, got %v", tc.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			token := tokenFromURL(t, out.URL)
			stored := f.repo.links[out.Link.ID]
			if string(stored.hash) != string(hashToken(token)) {
				t.Fatal("stored hash does not match the returned token")
			}
			if string(stored.hash) == token {
				t.Fatal("token stored in plaintext")
			}
			if want := f.now.Add(time.Duration(tc.days) * 24 * time.Hour); !out.Link.ExpiresAt.Equal(want) {
				t.Fatalf("expires_at = %v, want %v", out.Link.ExpiresAt, want)
			}
			if out.Link.Status != LinkActive {
				t.Fatalf("status = %s", out.Link.Status)
			}
		})
	}
}

func TestCreateLinkActiveLimit(t *testing.T) {
	f := newFixture(t)
	created := f.create(t)
	ctx := context.Background()
	var first uuid.UUID
	for i := 0; i < maxActiveLinks; i++ {
		out, err := f.svc.CreateLink(ctx, f.owner, created.ID, "x", 7)
		if err != nil {
			t.Fatalf("link %d: %v", i, err)
		}
		if i == 0 {
			first = out.Link.ID
		}
	}
	if _, err := f.svc.CreateLink(ctx, f.owner, created.ID, "x", 7); !isValidation(err) {
		t.Fatalf("21st active link: want 422, got %v", err)
	}
	if _, err := f.svc.RevokeLink(ctx, f.owner, created.ID, first); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.CreateLink(ctx, f.owner, created.ID, "x", 7); err != nil {
		t.Fatalf("revoked links should not count: %v", err)
	}
}

func TestExtendLink(t *testing.T) {
	tests := []struct {
		name    string
		setup   func(f *fixture, l *fakeLink)
		days    int
		wantErr string
	}{
		{"extend 30 to 90", func(*fixture, *fakeLink) {}, 90, ""},
		{"same length is not later", func(*fixture, *fakeLink) {}, 30, "later than"},
		{"shorter is refused", func(*fixture, *fakeLink) {}, 7, "later than"},
		{"invalid days", func(*fixture, *fakeLink) {}, 60, "7, 30 or 90"},
		{"expired link", func(f *fixture, l *fakeLink) { l.ExpiresAt = f.now.Add(-time.Minute) }, 90, "only active"},
		{"revoked link", func(f *fixture, l *fakeLink) { l.RevokedAt = &f.now }, 90, "only active"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			created := f.create(t)
			out, err := f.svc.CreateLink(context.Background(), f.owner, created.ID, "Sam", 30)
			if err != nil {
				t.Fatal(err)
			}
			tc.setup(f, f.repo.links[out.Link.ID])
			got, err := f.svc.ExtendLink(context.Background(), f.owner, created.ID, out.Link.ID, tc.days)
			if tc.wantErr != "" {
				if !isValidation(err) || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("want %q, got %v", tc.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !got.ExpiresAt.Equal(f.now.Add(90 * 24 * time.Hour)) {
				t.Fatalf("expires_at = %v", got.ExpiresAt)
			}
		})
	}
}

func TestRevokeIsIdempotentAndImmediate(t *testing.T) {
	f := newFixture(t)
	created := f.create(t)
	ctx := context.Background()
	out, err := f.svc.CreateLink(ctx, f.owner, created.ID, "Sam", 30)
	if err != nil {
		t.Fatal(err)
	}
	token := tokenFromURL(t, out.URL)
	if _, err := f.svc.View(ctx, token, true); err != nil {
		t.Fatalf("active link: %v", err)
	}

	first, err := f.svc.RevokeLink(ctx, f.owner, created.ID, out.Link.ID)
	if err != nil {
		t.Fatal(err)
	}
	f.now = f.now.Add(time.Hour)
	second, err := f.svc.RevokeLink(ctx, f.owner, created.ID, out.Link.ID)
	if err != nil {
		t.Fatal(err)
	}
	if first.Status != LinkRevoked || !first.RevokedAt.Equal(*second.RevokedAt) {
		t.Fatalf("revoke not idempotent: %v then %v", first.RevokedAt, second.RevokedAt)
	}
	if _, err := f.svc.View(ctx, token, true); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("revoked link still viewable: %v", err)
	}
}

// viewerCase sets up one way a link can be unusable and returns the token.
type viewerCase struct {
	name          string
	token         func(t *testing.T, f *fixture) string
	originAllowed bool
	wantOK        bool
}

func viewerCases() []viewerCase {
	newLink := func(t *testing.T, f *fixture) (string, uuid.UUID, uuid.UUID) {
		t.Helper()
		created := f.create(t)
		out, err := f.svc.CreateLink(context.Background(), f.owner, created.ID, "Sam", 7)
		if err != nil {
			t.Fatal(err)
		}
		return tokenFromURL(t, out.URL), created.ID, out.Link.ID
	}
	return []viewerCase{
		{"active", func(t *testing.T, f *fixture) string { tok, _, _ := newLink(t, f); return tok }, true, true},
		{"unknown token", func(t *testing.T, f *fixture) string {
			tok, _, _ := generateToken()
			return tok
		}, true, false},
		{"malformed token", func(*testing.T, *fixture) string { return "%%not-a-token" }, true, false},
		{"empty token", func(*testing.T, *fixture) string { return "" }, true, false},
		{"very long token", func(*testing.T, *fixture) string { return strings.Repeat("a", 4096) }, true, false},
		{"expired", func(t *testing.T, f *fixture) string {
			tok, _, id := newLink(t, f)
			f.repo.links[id].ExpiresAt = f.now.Add(-time.Second)
			return tok
		}, true, false},
		{"revoked", func(t *testing.T, f *fixture) string {
			tok, pid, id := newLink(t, f)
			if _, err := f.svc.RevokeLink(context.Background(), f.owner, pid, id); err != nil {
				t.Fatal(err)
			}
			return tok
		}, true, false},
		{"packet deleted", func(t *testing.T, f *fixture) string {
			tok, pid, _ := newLink(t, f)
			if err := f.svc.Delete(context.Background(), f.owner, pid); err != nil {
				t.Fatal(err)
			}
			return tok
		}, true, false},
		{"account deleted", func(t *testing.T, f *fixture) string {
			tok, pid, _ := newLink(t, f)
			// The database cascades from users; the fake models the result.
			if err := f.repo.DeletePacket(context.Background(), f.owner, pid); err != nil {
				t.Fatal(err)
			}
			return tok
		}, true, false},
		{"custom domain origin", func(t *testing.T, f *fixture) string { tok, _, _ := newLink(t, f); return tok }, false, false},
	}
}

func TestViewFailuresAreIndistinguishable(t *testing.T) {
	for _, tc := range viewerCases() {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			token := tc.token(t, f)
			out, err := f.svc.View(context.Background(), token, tc.originAllowed)
			if tc.wantOK {
				if err != nil {
					t.Fatalf("active link: %v", err)
				}
				if out.Document.Title == "" || !out.ExpiresAt.Equal(f.now.Add(7*24*time.Hour)) {
					t.Fatalf("unexpected response %+v", out)
				}
				return
			}
			if err != ErrUnavailable { //nolint:errorlint // must be the exact sentinel, not a wrapped variant
				t.Fatalf("want exactly ErrUnavailable, got %v", err)
			}
		})
	}
}

func TestRecordOpen(t *testing.T) {
	tests := []struct {
		name      string
		viewer    func(f *fixture) *uuid.UUID
		expire    bool
		origin    bool
		wantCount int
	}{
		{"anonymous reader counted", func(*fixture) *uuid.UUID { return nil }, false, true, 1},
		{"other signed in user counted", func(f *fixture) *uuid.UUID { return &f.other }, false, true, 1},
		{"owner not counted", func(f *fixture) *uuid.UUID { return &f.owner }, false, true, 0},
		{"expired not counted", func(*fixture) *uuid.UUID { return nil }, true, true, 0},
		{"custom domain not counted", func(*fixture) *uuid.UUID { return nil }, false, false, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			created := f.create(t)
			out, err := f.svc.CreateLink(context.Background(), f.owner, created.ID, "Sam", 7)
			if err != nil {
				t.Fatal(err)
			}
			if tc.expire {
				f.repo.links[out.Link.ID].ExpiresAt = f.now.Add(-time.Second)
			}
			token := tokenFromURL(t, out.URL)
			if err := f.svc.RecordOpen(context.Background(), token, tc.viewer(f), tc.origin); err != nil {
				t.Fatal(err)
			}
			l := f.repo.links[out.Link.ID]
			if l.OpenCount != tc.wantCount {
				t.Fatalf("open_count = %d, want %d", l.OpenCount, tc.wantCount)
			}
			if tc.wantCount > 0 && (l.FirstOpenedAt == nil || l.LastOpenedAt == nil) {
				t.Fatal("open timestamps not set")
			}
		})
	}

	t.Run("unknown token is silent", func(t *testing.T) {
		f := newFixture(t)
		if err := f.svc.RecordOpen(context.Background(), "nope", nil, true); err != nil {
			t.Fatal(err)
		}
		if f.repo.opens != 0 {
			t.Fatal("counted an unknown token")
		}
	})
}

func TestSourceNarrowsSkillEvidence(t *testing.T) {
	f := newFixture(t)
	jobID := uuid.New()
	sk := f.repo.skills[f.skill]
	sk.skill.Evidence = append(sk.skill.Evidence,
		EvidenceRef{SourceType: TypeWin, SourceID: uuid.New()}, // outside the range
		EvidenceRef{SourceType: "job", SourceID: jobID},
	)
	f.repo.skills[f.skill] = sk
	f.repo.skills[uuid.New()] = ownedSkill{owner: f.owner, skill: SkillContent{Name: "Unlinked", Evidence: []EvidenceRef{}}}

	src, err := f.svc.Source(context.Background(), f.owner, "2026-04-01", "2026-09-30", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(src.Skills) != 1 || len(src.Skills[0].Evidence) != 1 || src.Skills[0].Evidence[0].SourceID != f.winA {
		t.Fatalf("skills = %+v", src.Skills)
	}
	if src.Counts != (SourceCounts{Wins: 2, Certifications: 1, Skills: 1}) {
		t.Fatalf("counts = %+v", src.Counts)
	}
	for _, w := range src.Wins {
		if w.ID == f.otherWn {
			t.Fatal("another user's win leaked into the source")
		}
	}

	if _, err := f.svc.Source(context.Background(), f.owner, "2026-09-30", "2026-04-01", nil); !isValidation(err) {
		t.Fatalf("reversed range: want 422, got %v", err)
	}
	if _, err := f.svc.Source(context.Background(), f.owner, "2020-01-01", "2026-01-01", nil); !isValidation(err) {
		t.Fatalf("over 24 months: want 422, got %v", err)
	}
}
