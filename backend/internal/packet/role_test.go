package packet

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// roleFixture links winA to roleA and winB to roleB, and adds an unlinked
// win in the same period.
type roleFixture struct {
	*fixture
	roleA, roleB, foreignRole uuid.UUID
	unlinked                  uuid.UUID
}

func newRoleFixture(t *testing.T) *roleFixture {
	t.Helper()
	f := &roleFixture{
		fixture:     newFixture(t),
		roleA:       uuid.New(),
		roleB:       uuid.New(),
		foreignRole: uuid.New(),
		unlinked:    uuid.New(),
	}
	f.repo.jobs[f.roleA] = ownedJob{owner: f.owner, title: "Senior Engineer", company: "Acme"}
	f.repo.jobs[f.roleB] = ownedJob{owner: f.owner, title: "Engineer", company: "Initech"}
	f.repo.jobs[f.foreignRole] = ownedJob{owner: f.other, title: "Spy", company: "Elsewhere"}

	a := f.repo.wins[f.winA]
	a.jobID = ptr(f.roleA)
	f.repo.wins[f.winA] = a
	b := f.repo.wins[f.winB]
	b.jobID = ptr(f.roleB)
	f.repo.wins[f.winB] = b
	f.repo.wins[f.unlinked] = ownedWin{owner: f.owner, win: WinContent{
		Title: "No role yet", OccurredOn: date("2026-07-01"), Category: "general", Tags: []TagRef{},
	}}
	return f
}

// writeWithRole includes every fixture win, as a client that ignored the
// filter would. A nil role is sent as an explicit null.
func (f *roleFixture) writeWithRole(role *uuid.UUID) WriteRequest {
	req := f.write()
	req.Items = append(req.Items, WriteItem{SourceType: TypeWin, SourceID: f.unlinked.String(), Included: true})
	req.RoleJobID = optional[string]{Set: true}
	if role != nil {
		req.RoleJobID.Value = ptr(role.String())
	}
	return req
}

// writeWithoutRoleKey is what a client that predates role_job_id sends.
func (f *roleFixture) writeWithoutRoleKey() WriteRequest {
	req := f.writeWithRole(nil)
	req.RoleJobID = optional[string]{}
	return req
}

func TestValidateWriteRole(t *testing.T) {
	f := newFixture(t)
	id := uuid.New()
	tests := []struct {
		name    string
		body    string
		wantSet bool
		want    *uuid.UUID
		wantErr bool
	}{
		{"absent key", `{}`, false, nil, false},
		{"explicit null means all wins", `{"role_job_id":null}`, true, nil, false},
		{"empty string means all wins", `{"role_job_id":""}`, true, nil, false},
		{"whitespace means all wins", `{"role_job_id":"   "}`, true, nil, false},
		{"valid id", `{"role_job_id":"` + id.String() + `"}`, true, &id, false},
		{"padded id", `{"role_job_id":"  ` + id.String() + ` "}`, true, &id, false},
		{"malformed id", `{"role_job_id":"not-a-uuid"}`, true, nil, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := f.write()
			if err := json.Unmarshal([]byte(tc.body), &req); err != nil {
				t.Fatalf("decoding body: %v", err)
			}
			v, err := validateWrite(req)
			if tc.wantErr {
				if !errors.Is(err, ErrRoleNotFound) || !isValidation(err) {
					t.Fatalf("want ErrRoleNotFound, got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if v.roleSet != tc.wantSet {
				t.Fatalf("roleSet = %v, want %v", v.roleSet, tc.wantSet)
			}
			if (v.roleID == nil) != (tc.want == nil) || (v.roleID != nil && *v.roleID != *tc.want) {
				t.Fatalf("roleID = %v, want %v", v.roleID, tc.want)
			}
		})
	}
}

func TestCreateRoleOwnership(t *testing.T) {
	tests := []struct {
		name      string
		role      func(f *roleFixture) *uuid.UUID
		wantErr   bool
		wantLabel *string
	}{
		{"no role", func(*roleFixture) *uuid.UUID { return nil }, false, nil},
		{"own role snapshots its label", func(f *roleFixture) *uuid.UUID { return &f.roleA }, false, ptr("Senior Engineer, Acme")},
		{"another user's role", func(f *roleFixture) *uuid.UUID { return &f.foreignRole }, true, nil},
		{"unknown role", func(*roleFixture) *uuid.UUID { return ptr(uuid.New()) }, true, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newRoleFixture(t)
			role := tc.role(f)
			d, err := f.svc.Create(context.Background(), f.owner, f.writeWithRole(role))
			if tc.wantErr {
				if !isValidation(err) || err.Error() != "role not found" {
					t.Fatalf("want 422 role not found, got %v", err)
				}
				if len(f.repo.packets) != 0 {
					t.Fatal("a packet was stored despite the bad role")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if (d.RoleJobID == nil) != (role == nil) || (role != nil && *d.RoleJobID != *role) {
				t.Fatalf("role_job_id = %v, want %v", d.RoleJobID, role)
			}
			if (d.RoleLabel == nil) != (tc.wantLabel == nil) || (d.RoleLabel != nil && *d.RoleLabel != *tc.wantLabel) {
				t.Fatalf("role_label = %v, want %v", d.RoleLabel, tc.wantLabel)
			}
			if d.RoleDeleted {
				t.Fatal("role_deleted on a fresh packet")
			}
		})
	}
}

func TestRoleLimitDropsWinsFromOtherRoles(t *testing.T) {
	tests := []struct {
		name          string
		role          func(f *roleFixture) *uuid.UUID
		wantWins      func(f *roleFixture) []uuid.UUID
		wantSkillIncl bool
	}{
		{"all wins keeps every win", func(*roleFixture) *uuid.UUID { return nil },
			func(f *roleFixture) []uuid.UUID { return []uuid.UUID{f.winA, f.winB, f.unlinked} }, true},
		{"role A keeps only its win", func(f *roleFixture) *uuid.UUID { return &f.roleA },
			func(f *roleFixture) []uuid.UUID { return []uuid.UUID{f.winA} }, true},
		// The skill's only evidence is winA, which role B drops, so it is unticked.
		{"role B drops the skill's evidence", func(f *roleFixture) *uuid.UUID { return &f.roleB },
			func(f *roleFixture) []uuid.UUID { return []uuid.UUID{f.winB} }, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newRoleFixture(t)
			d, err := f.svc.Create(context.Background(), f.owner, f.writeWithRole(tc.role(f)))
			if err != nil {
				t.Fatal(err)
			}
			want := map[uuid.UUID]bool{}
			for _, id := range tc.wantWins(f) {
				want[id] = true
			}
			got := map[uuid.UUID]bool{}
			for _, it := range d.Items {
				switch it.SourceType {
				case TypeWin:
					got[it.SourceID] = true
				case TypeSkill:
					if it.Included != tc.wantSkillIncl {
						t.Fatalf("skill included = %v, want %v", it.Included, tc.wantSkillIncl)
					}
				case TypeCertification:
					if !it.Included {
						t.Fatal("certifications must not be limited by role")
					}
				}
			}
			if len(got) != len(want) {
				t.Fatalf("wins = %v, want %v", got, want)
			}
			for id := range want {
				if !got[id] {
					t.Fatalf("win %s missing", id)
				}
			}
			// Document items carry opaque item ids, so compare by title.
			titles := map[string]bool{}
			for id := range want {
				titles[f.repo.wins[id].win.Title] = true
			}
			docItems := d.Document.Highlights
			for _, sec := range d.Document.Sections {
				docItems = append(docItems, sec.Items...)
			}
			for _, it := range docItems {
				if !titles[it.Title] {
					t.Fatalf("document contains %q from another role", it.Title)
				}
			}
		})
	}
}

func TestRoleLimitKeepsSavedCopyOfDeletedWin(t *testing.T) {
	f := newRoleFixture(t)
	created, err := f.svc.Create(context.Background(), f.owner, f.writeWithRole(nil))
	if err != nil {
		t.Fatal(err)
	}
	delete(f.repo.wins, f.winB)

	d, err := f.svc.Update(context.Background(), f.owner, created.ID, f.writeWithRole(&f.roleA))
	if err != nil {
		t.Fatal(err)
	}
	var kept bool
	for _, it := range d.Items {
		if it.SourceID == f.winB {
			kept = it.SourceStatus == StatusDeleted
		}
		if it.SourceID == f.unlinked {
			t.Fatal("unlinked live win kept under a role")
		}
	}
	if !kept {
		t.Fatal("included deleted win lost its saved copy")
	}
}

func TestDriftWithRole(t *testing.T) {
	tests := []struct {
		name        string
		role        func(f *roleFixture) *uuid.UUID
		deleteRole  bool
		wantAdded   int
		wantLabel   *string
		wantDeleted bool
	}{
		// New wins: one on role A, one on role B, one unlinked.
		{"all wins counts every new win", func(*roleFixture) *uuid.UUID { return nil }, false, 3, nil, false},
		{"role counts only its new wins", func(f *roleFixture) *uuid.UUID { return &f.roleA }, false, 1, ptr("Senior Engineer, Acme"), false},
		{"deleted role counts nothing", func(f *roleFixture) *uuid.UUID { return &f.roleA }, true, 0, ptr("Senior Engineer, Acme"), true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newRoleFixture(t)
			role := tc.role(f)
			created, err := f.svc.Create(context.Background(), f.owner, f.writeWithRole(role))
			if err != nil {
				t.Fatal(err)
			}
			newWin := func(job *uuid.UUID) {
				f.repo.wins[uuid.New()] = ownedWin{owner: f.owner, jobID: job, win: WinContent{
					Title: "Later", OccurredOn: date("2026-08-01"), Category: "general", Tags: []TagRef{},
				}}
			}
			newWin(&f.roleA)
			newWin(&f.roleB)
			newWin(nil)
			if tc.deleteRole {
				f.repo.deleteJob(f.roleA)
			}

			d, err := f.svc.Get(context.Background(), f.owner, created.ID)
			if err != nil {
				t.Fatal(err)
			}
			if d.Drift.Added != tc.wantAdded {
				t.Fatalf("added = %d, want %d", d.Drift.Added, tc.wantAdded)
			}
			if d.RoleDeleted != tc.wantDeleted {
				t.Fatalf("role_deleted = %v, want %v", d.RoleDeleted, tc.wantDeleted)
			}
			if tc.wantDeleted && d.RoleJobID != nil {
				t.Fatal("deleted role still has an id")
			}
			if (d.RoleLabel == nil) != (tc.wantLabel == nil) || (d.RoleLabel != nil && *d.RoleLabel != *tc.wantLabel) {
				t.Fatalf("role_label = %v, want %v", d.RoleLabel, tc.wantLabel)
			}
			list := mustList(t, f.svc, f.owner)
			if len(list) != 1 || list[0].RoleDeleted != tc.wantDeleted || list[0].DriftCount != d.DriftCount {
				t.Fatalf("list summary disagrees with detail: %+v", list)
			}
		})
	}
}

func TestUpdateRole(t *testing.T) {
	tests := []struct {
		name        string
		prepare     func(f *roleFixture)
		req         func(f *roleFixture) WriteRequest
		wantErr     string
		wantRole    func(f *roleFixture) *uuid.UUID
		wantLabel   *string
		wantDeleted bool
	}{
		{"absent key keeps the live role and still drops other roles' wins",
			func(*roleFixture) {},
			func(f *roleFixture) WriteRequest { return f.writeWithoutRoleKey() },
			"", func(f *roleFixture) *uuid.UUID { return &f.roleA }, ptr("Senior Engineer, Acme"), false},
		{"absent key on a deleted role asks for a choice",
			func(f *roleFixture) { f.repo.deleteJob(f.roleA) },
			func(f *roleFixture) WriteRequest { return f.writeWithoutRoleKey() },
			"has been deleted", func(*roleFixture) *uuid.UUID { return nil }, ptr("Senior Engineer, Acme"), true},
		{"explicit null clears the role",
			func(*roleFixture) {},
			func(f *roleFixture) WriteRequest { return f.writeWithRole(nil) },
			"", func(*roleFixture) *uuid.UUID { return nil }, nil, false},
		{"explicit value switches the role",
			func(*roleFixture) {},
			func(f *roleFixture) WriteRequest { return f.writeWithRole(&f.roleB) },
			"", func(f *roleFixture) *uuid.UUID { return &f.roleB }, ptr("Engineer, Initech"), false},
		{"explicit null on a deleted role lifts the limit and the snapshot",
			func(f *roleFixture) { f.repo.deleteJob(f.roleA) },
			func(f *roleFixture) WriteRequest { return f.writeWithRole(nil) },
			"", func(*roleFixture) *uuid.UUID { return nil }, nil, false},
		{"renamed role shows the live label",
			func(f *roleFixture) {
				j := f.repo.jobs[f.roleA]
				j.title = "Staff Engineer"
				f.repo.jobs[f.roleA] = j
			},
			func(f *roleFixture) WriteRequest { return f.writeWithRole(&f.roleA) },
			"", func(f *roleFixture) *uuid.UUID { return &f.roleA }, ptr("Staff Engineer, Acme"), false},
		{"switching to another user's role is refused",
			func(*roleFixture) {},
			func(f *roleFixture) WriteRequest { return f.writeWithRole(&f.foreignRole) },
			"role not found", func(f *roleFixture) *uuid.UUID { return &f.roleA }, ptr("Senior Engineer, Acme"), false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newRoleFixture(t)
			created, err := f.svc.Create(context.Background(), f.owner, f.writeWithRole(&f.roleA))
			if err != nil {
				t.Fatal(err)
			}
			tc.prepare(f)
			_, err = f.svc.Update(context.Background(), f.owner, created.ID, tc.req(f))
			if tc.wantErr == "" && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tc.wantErr != "" && (!isValidation(err) || !strings.Contains(err.Error(), tc.wantErr)) {
				t.Fatalf("want 422 containing %q, got %v", tc.wantErr, err)
			}
			d, err := f.svc.Get(context.Background(), f.owner, created.ID)
			if err != nil {
				t.Fatal(err)
			}
			wantRole := tc.wantRole(f)
			if (d.RoleJobID == nil) != (wantRole == nil) || (d.RoleJobID != nil && *d.RoleJobID != *wantRole) {
				t.Fatalf("role_job_id = %v, want %v", d.RoleJobID, wantRole)
			}
			if (d.RoleLabel == nil) != (tc.wantLabel == nil) || (d.RoleLabel != nil && *d.RoleLabel != *tc.wantLabel) {
				t.Fatalf("role_label = %v, want %v", d.RoleLabel, tc.wantLabel)
			}
			if d.RoleDeleted != tc.wantDeleted {
				t.Fatalf("role_deleted = %v, want %v", d.RoleDeleted, tc.wantDeleted)
			}
			if wantRole != nil {
				for _, it := range d.Items {
					if it.SourceType == TypeWin && f.repo.wins[it.SourceID].jobID != nil && *f.repo.wins[it.SourceID].jobID != *wantRole {
						t.Fatalf("win %s from another role kept", it.SourceID)
					}
				}
			}
		})
	}
}

func TestCreateWithoutRoleKeyHasNoRole(t *testing.T) {
	f := newRoleFixture(t)
	d, err := f.svc.Create(context.Background(), f.owner, f.writeWithoutRoleKey())
	if err != nil {
		t.Fatal(err)
	}
	if d.RoleJobID != nil || d.RoleLabel != nil || d.RoleDeleted {
		t.Fatalf("role = %v %v %v, want none", d.RoleJobID, d.RoleLabel, d.RoleDeleted)
	}
}

func TestSourceRoleFilter(t *testing.T) {
	tests := []struct {
		name       string
		role       func(f *roleFixture) *uuid.UUID
		wantErr    bool
		wantWins   func(f *roleFixture) []uuid.UUID
		wantCounts SourceCounts
	}{
		{"no role", func(*roleFixture) *uuid.UUID { return nil }, false,
			func(f *roleFixture) []uuid.UUID { return []uuid.UUID{f.winA, f.winB, f.unlinked} },
			SourceCounts{Wins: 3, Certifications: 1, Skills: 1}},
		{"role A keeps its win and the skill it evidences", func(f *roleFixture) *uuid.UUID { return &f.roleA }, false,
			func(f *roleFixture) []uuid.UUID { return []uuid.UUID{f.winA} },
			SourceCounts{Wins: 1, Certifications: 1, Skills: 1}},
		{"role B has no skills", func(f *roleFixture) *uuid.UUID { return &f.roleB }, false,
			func(f *roleFixture) []uuid.UUID { return []uuid.UUID{f.winB} },
			SourceCounts{Wins: 1, Certifications: 1, Skills: 0}},
		{"another user's role", func(f *roleFixture) *uuid.UUID { return &f.foreignRole }, true, nil, SourceCounts{}},
		{"unknown role", func(*roleFixture) *uuid.UUID { return ptr(uuid.New()) }, true, nil, SourceCounts{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newRoleFixture(t)
			src, err := f.svc.Source(context.Background(), f.owner, "2026-04-01", "2026-09-30", tc.role(f))
			if tc.wantErr {
				if !errors.Is(err, ErrRoleNotFound) || !isValidation(err) {
					t.Fatalf("want ErrRoleNotFound, got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			want := tc.wantWins(f)
			if len(src.Wins) != len(want) {
				t.Fatalf("wins = %+v, want %v", src.Wins, want)
			}
			for _, id := range want {
				found := false
				for _, w := range src.Wins {
					found = found || w.ID == id
				}
				if !found {
					t.Fatalf("win %s missing", id)
				}
			}
			if src.Counts != tc.wantCounts {
				t.Fatalf("counts = %+v, want %+v", src.Counts, tc.wantCounts)
			}
			if src.UnlinkedWinCount != 1 {
				t.Fatalf("unlinked_win_count = %d, want 1 whatever the filter", src.UnlinkedWinCount)
			}
		})
	}
}

func TestSourceHandlerJobIDErrors(t *testing.T) {
	f := newRoleFixture(t)
	gin.SetMode(gin.TestMode)
	h := NewHandler(f.svc, nil, "", testFrontendURL)
	r := gin.New()
	r.GET("/packets/source", func(c *gin.Context) { c.Set("user_id", f.owner); h.Source(c) })

	tests := []struct {
		name  string
		jobID string
		want  int
	}{
		{"no job_id", "", http.StatusOK},
		{"own role", f.roleA.String(), http.StatusOK},
		{"malformed", "abc", http.StatusBadRequest},
		{"another user's role", f.foreignRole.String(), http.StatusUnprocessableEntity},
		{"unknown role", uuid.NewString(), http.StatusUnprocessableEntity},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			target := "/packets/source?from=2026-04-01&to=2026-09-30"
			if tc.jobID != "" {
				target += "&job_id=" + tc.jobID
			}
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, target, nil))
			if w.Code != tc.want {
				t.Fatalf("status = %d, want %d, body %s", w.Code, tc.want, w.Body)
			}
			if tc.want == http.StatusUnprocessableEntity && !strings.Contains(w.Body.String(), "role not found") {
				t.Fatalf("body = %s", w.Body)
			}
		})
	}
}

func TestSharedViewNeverCarriesRole(t *testing.T) {
	f := newRoleFixture(t)
	created, err := f.svc.Create(context.Background(), f.owner, f.writeWithRole(&f.roleA))
	if err != nil {
		t.Fatal(err)
	}
	link, err := f.svc.CreateLink(context.Background(), f.owner, created.ID, "Manager", 7)
	if err != nil {
		t.Fatal(err)
	}
	view, err := f.svc.View(context.Background(), tokenFromURL(t, link.URL), true)
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(view)
	if err != nil {
		t.Fatal(err)
	}
	for _, leak := range []string{"role", "Acme", "Senior Engineer"} {
		if strings.Contains(string(b), leak) {
			t.Fatalf("shared view contains %q: %s", leak, b)
		}
	}
}
