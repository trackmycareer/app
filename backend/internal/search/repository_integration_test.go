//go:build integration

package search

// Run against a scratch database only, never the running service's database:
//
//	TEST_DATABASE_URL=postgres://... go test -tags integration ./internal/search/
//
// The test runs every migration, creates two users with overlapping data and
// deletes them (and, by cascade, their data) when it finishes.

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/trackmycareer/app/internal/database"
)

type fixture struct {
	pool *pgxpool.Pool
	svc  *Service
	a, b uuid.UUID
	ids  map[string]uuid.UUID
}

func setup(t *testing.T) *fixture {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	if err := database.RunMigrations(url); err != nil {
		t.Fatalf("migrations: %v", err)
	}
	ctx := context.Background()
	pool, err := database.NewPool(ctx, url)
	if err != nil {
		t.Fatalf("pool: %v", err)
	}
	f := &fixture{pool: pool, svc: NewService(NewRepository(pool)), ids: map[string]uuid.UUID{}}
	f.a = f.insert(t, `INSERT INTO users (email, name, email_verified) VALUES ($1, 'Search A', TRUE) RETURNING id`,
		"search-a-"+uuid.NewString()+"@example.test")
	f.b = f.insert(t, `INSERT INTO users (email, name, email_verified) VALUES ($1, 'Search B', TRUE) RETURNING id`,
		"search-b-"+uuid.NewString()+"@example.test")
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM users WHERE id = ANY($1)`, []uuid.UUID{f.a, f.b})
		pool.Close()
	})
	f.seed(t)
	return f
}

func (f *fixture) insert(t *testing.T, sql string, args ...any) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := f.pool.QueryRow(context.Background(), sql, args...).Scan(&id); err != nil {
		t.Fatalf("insert %q: %v", sql, err)
	}
	return id
}

func (f *fixture) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := f.pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("exec %q: %v", sql, err)
	}
}

func (f *fixture) win(t *testing.T, key string, user uuid.UUID, title, desc, occurred string) uuid.UUID {
	id := f.insert(t, `INSERT INTO wins (user_id, title, description, occurred_on, category)
		VALUES ($1, $2, $3, $4::date, 'general') RETURNING id`, user, title, desc, occurred)
	f.ids[key] = id
	return id
}

func (f *fixture) tag(t *testing.T, key string, user uuid.UUID, name string) uuid.UUID {
	id := f.insert(t, `INSERT INTO tags (user_id, name, colour) VALUES ($1, $2, '#5a7a62') RETURNING id`, user, name)
	f.ids[key] = id
	return id
}

// seed gives both users a record of every type that matches "kubernetes", so
// every per type query and scan runs, plus records for the specific checks.
func (f *fixture) seed(t *testing.T) {
	for _, u := range []struct {
		key  string
		user uuid.UUID
	}{{"a", f.a}, {"b", f.b}} {
		k := u.key
		f.win(t, k+" win", u.user, "Kubernetes rollout", "Moved every service to Kubernetes.", "2026-03-14")
		f.ids[k+" job"] = f.insert(t, `INSERT INTO jobs (user_id, company, title, start_date, end_date, responsibilities, notes)
			VALUES ($1, 'Acme Ltd', 'Platform engineer', '2021-04-01', '2023-06-30', 'Ran the Kubernetes clusters', NULL) RETURNING id`, u.user)
		f.ids[k+" cert"] = f.insert(t, `INSERT INTO certifications (user_id, name, provider, status, earned_date, study_notes)
			VALUES ($1, 'Certified Kubernetes Administrator', 'Linux Foundation', 'passed', '2025-11-02', 'kubectl drills') RETURNING id`, u.user)
		f.ids[k+" skill"] = f.insert(t, `INSERT INTO skills (user_id, name, category, proficiency, notes)
			VALUES ($1, 'Kubernetes', 'Infrastructure', 3, 'Daily use') RETURNING id`, u.user)
		f.ids[k+" application"] = f.insert(t, `INSERT INTO applications (user_id, company, title, status, salary, applied_date, notes)
			VALUES ($1, 'Kube Co', 'Site reliability engineer', 'interview', '£95,000', '2026-02-01', NULL) RETURNING id`, u.user)
		f.ids[k+" packet"] = f.insert(t, `INSERT INTO review_packets (user_id, title, period_preset, period_start, period_end, template, intro, goals, document)
			VALUES ($1, 'H1 review', 'custom', '2026-01-01', '2026-06-30', 'brag_doc', 'A Kubernetes heavy half', '', '{}'::jsonb) RETURNING id`, u.user)
		f.tag(t, k+" tag", u.user, "kubernetes")
	}

	// Salary only: the token appears nowhere but in salary.
	f.ids["salary app"] = f.insert(t, `INSERT INTO applications (user_id, company, title, status, salary)
		VALUES ($1, 'Plain Co', 'Analyst', 'applied', 'zebrafinch 123456') RETURNING id`, f.a)

	// Stemming and phrases.
	f.win(t, "migration", f.a, "Billing migration", "We cut over in two weekends.", "2026-01-10")
	f.win(t, "phrase", f.a, "Vendor review", "Delivered a cost saving of 30 percent.", "2026-01-11")
	f.win(t, "reversed", f.a, "Vendor exit", "Saving money cost us time.", "2026-01-12")

	// Matched only through a tag name.
	obsTag := f.tag(t, "observability tag", f.a, "observability")
	tagged := f.win(t, "tagged", f.a, "Dashboards for on call", "Fewer pages at night.", "2026-02-02")
	f.exec(t, `INSERT INTO win_tags (win_id, tag_id) VALUES ($1, $2)`, tagged, obsTag)

	// Title hit against a newer body hit.
	f.win(t, "title hit", f.a, "Zeppelin launch", "Shipped on time.", "2025-01-01")
	f.win(t, "body hit", f.a, "Quarterly launch", "Named after the zeppelin.", "2026-05-01")

	// B's own tag on B's own win, used for the foreign tag filter.
	f.exec(t, `INSERT INTO win_tags (win_id, tag_id) VALUES ($1, $2)`, f.ids["b win"], f.ids["b tag"])
}

func collectIDs(res PaletteResult) map[uuid.UUID]string {
	out := map[uuid.UUID]string{}
	for _, g := range res.Groups {
		for _, it := range g.Items {
			out[it.ID] = g.Type
		}
	}
	return out
}

func TestIntegrationUserIsolation(t *testing.T) {
	f := setup(t)
	ctx := context.Background()

	res, err := f.svc.Palette(ctx, f.a, "kubernetes")
	if err != nil {
		t.Fatal(err)
	}
	got := collectIDs(res)
	for _, typ := range []string{"win", "job", "cert", "skill", "application", "packet", "tag"} {
		if _, ok := got[f.ids["a "+typ]]; !ok {
			t.Errorf("A's %s is missing from A's palette", typ)
		}
		if _, ok := got[f.ids["b "+typ]]; ok {
			t.Errorf("B's %s appears in A's palette", typ)
		}
	}
	for _, typ := range Order {
		page, err := f.svc.Results(ctx, f.a, ResultsParams{Q: "kubernetes", Type: typ, Limit: "50"})
		if err != nil {
			t.Fatalf("%s: %v", typ, err)
		}
		for _, it := range page.Items {
			for k, id := range f.ids {
				if strings.HasPrefix(k, "b ") && id == it.ID {
					t.Errorf("B's %s appears in A's %s results", k, typ)
				}
			}
		}
	}

	// win_count on A's tag counts only A's wins.
	for _, g := range res.Groups {
		if g.Type != TypeTag {
			continue
		}
		for _, it := range g.Items {
			if n := it.Meta.(TagMeta).WinCount; n != 0 {
				t.Errorf("A's kubernetes tag has no wins, win_count = %d", n)
			}
		}
	}

	// A foreign tag id matches nothing.
	page, err := f.svc.Results(ctx, f.a, ResultsParams{Q: "kubernetes", Type: "win", Tag: f.ids["b tag"].String()})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 0 {
		t.Fatalf("foreign tag filter returned %d wins", page.Total)
	}

	// A link the app never makes: B's tag on A's win. B's tag name must not
	// match A's win, and A's win must not show B's tag.
	foreign := f.tag(t, "b heliotrope", f.b, "heliotrope")
	f.exec(t, `INSERT INTO win_tags (win_id, tag_id) VALUES ($1, $2)`, f.ids["a win"], foreign)
	cross, err := f.svc.Palette(ctx, f.a, "heliotrope")
	if err != nil {
		t.Fatal(err)
	}
	if cross.Total != 0 {
		t.Fatalf("B's tag name matched %d of A's records", cross.Total)
	}
	page, err = f.svc.Results(ctx, f.a, ResultsParams{Q: "kubernetes", Type: "win", Limit: "50"})
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range page.Items {
		for _, tag := range it.Meta.(WinMeta).Tags {
			if tag.ID == foreign {
				t.Fatal("A's win shows B's tag")
			}
		}
	}
}

// The search statement_timeout is SET LOCAL, so it must end with the search
// transaction and never stay on a pooled connection.
func TestIntegrationStatementTimeoutDoesNotLeak(t *testing.T) {
	f := setup(t)
	ctx := context.Background()

	var before string
	if err := f.pool.QueryRow(ctx, `SHOW statement_timeout`).Scan(&before); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 5; i++ {
		if _, err := f.svc.Palette(ctx, f.a, "kubernetes"); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 5; i++ {
		var after string
		if err := f.pool.QueryRow(ctx, `SHOW statement_timeout`).Scan(&after); err != nil {
			t.Fatal(err)
		}
		if after != before {
			t.Fatalf("statement_timeout is %q after a search, was %q", after, before)
		}
	}
}

func TestIntegrationSalaryNeverMatchedOrReturned(t *testing.T) {
	f := setup(t)
	ctx := context.Background()

	res, err := f.svc.Palette(ctx, f.a, "zebrafinch")
	if err != nil {
		t.Fatal(err)
	}
	if res.Total != 0 {
		t.Fatalf("salary only text matched %d records", res.Total)
	}

	for _, q := range []string{"analyst", "kube co", "site reliability"} {
		page, err := f.svc.Results(ctx, f.a, ResultsParams{Q: q, Type: "application"})
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(page)
		for _, leak := range []string{"zebrafinch", "123456", "95,000", "salary"} {
			if strings.Contains(string(raw), leak) {
				t.Fatalf("response for %q contains %q: %s", q, leak, raw)
			}
		}
	}
}

func TestIntegrationMatching(t *testing.T) {
	f := setup(t)
	ctx := context.Background()

	has := func(q, typ, key string) bool {
		t.Helper()
		page, err := f.svc.Results(ctx, f.a, ResultsParams{Q: q, Type: typ, Limit: "50"})
		if err != nil {
			t.Fatalf("%q: %v", q, err)
		}
		for _, it := range page.Items {
			if it.ID == f.ids[key] {
				return true
			}
		}
		return false
	}

	tests := []struct {
		name string
		q    string
		typ  string
		key  string
		want bool
	}{
		{"prefix kube finds Kubernetes", "kube", "skill", "a skill", true},
		{"prefix migrati finds migration", "migrati", "win", "migration", true},
		{"stemmed complete word", "migrated billing", "win", "migration", true},
		{"phrase matches in order", `"cost saving"`, "win", "phrase", true},
		{"phrase does not match reversed words", `"cost saving"`, "win", "reversed", false},
		{"win matched only by its tag name", "observability", "win", "tagged", true},
		{"node style token does not break the query", "node.js", "win", "migration", false},
		{"injection attempt is harmless", `'; DROP TABLE wins; --`, "win", "migration", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := has(tt.q, tt.typ, tt.key); got != tt.want {
				t.Fatalf("%q in %s: got %v, want %v", tt.q, tt.typ, got, tt.want)
			}
		})
	}

	res, err := f.svc.Palette(ctx, f.a, `"the of"`)
	if err != nil {
		t.Fatal(err)
	}
	if res.Searchable {
		t.Fatal("a stop word only phrase must not be searchable")
	}
}

func TestIntegrationRankingAndTotals(t *testing.T) {
	f := setup(t)
	ctx := context.Background()

	page, err := f.svc.Results(ctx, f.a, ResultsParams{Q: "zeppelin", Type: "win"})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 2 || page.Items[0].ID != f.ids["title hit"] || page.Items[1].ID != f.ids["body hit"] {
		t.Fatalf("title hit must come before the newer body hit: %+v", page.Items)
	}

	newest, err := f.svc.Results(ctx, f.a, ResultsParams{Q: "zeppelin", Type: "win", Sort: "newest"})
	if err != nil {
		t.Fatal(err)
	}
	if newest.Items[0].ID != f.ids["body hit"] {
		t.Fatal("newest order must put the newer win first")
	}

	// COUNT(1) OVER () totals agree with the count queries for every type.
	for _, typ := range Order {
		page, err := f.svc.Results(ctx, f.a, ResultsParams{Q: "kubernetes", Type: typ, Limit: "1"})
		if err != nil {
			t.Fatal(err)
		}
		if page.Total != page.Counts[typ] {
			t.Errorf("%s: page total %d, count query %d", typ, page.Total, page.Counts[typ])
		}
	}

	// Date filters: the job (2021 to 2023) overlaps 2022, skills and tags drop out.
	dated, err := f.svc.Results(ctx, f.a, ResultsParams{Q: "kubernetes", Type: "job", DateFrom: "2022-01-01", DateTo: "2022-12-31"})
	if err != nil {
		t.Fatal(err)
	}
	if dated.Total != 1 || dated.Counts[TypeSkill] != 0 || dated.Counts[TypeTag] != 0 {
		t.Fatalf("date filter: total %d, counts %v", dated.Total, dated.Counts)
	}
}

func TestIntegrationLongTextIsWritable(t *testing.T) {
	f := setup(t)
	ctx := context.Background()

	var b strings.Builder
	for b.Len() < 150000 {
		b.WriteString("lorem" + uuid.NewString()[:8] + " ")
	}
	id := f.win(t, "long", f.a, "Long write up about telemetry", b.String(), "2026-04-01")

	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	page, err := f.svc.Results(ctx, f.a, ResultsParams{Q: "telemetry", Type: "win"})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 || page.Items[0].ID != id {
		t.Fatalf("long win not found: %+v", page.Items)
	}
}
