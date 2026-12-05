package search

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// allSQL returns every SQL string the package can send, keyed by a readable
// name.
func allSQL() map[string]string {
	m := map[string]string{
		"win tags":          winTagsSQL,
		"lexemes":           lexemeSQL,
		"analysis":          analysisSQL,
		"statement timeout": statementTimeoutSQL,
	}
	for typ, t := range typeQueries {
		m[typ+" count"] = t.countSQL()
		m[typ+" page relevance"] = t.pageSQL(SortRelevance)
		m[typ+" page newest"] = t.pageSQL(SortNewest)
	}
	return m
}

// tableFreeSQL read no table, so they have no user to scope to.
var tableFreeSQL = map[string]bool{"lexemes": true, "analysis": true, "statement timeout": true}

// userTables are the tables with a user_id column that search reads.
const userTables = `wins|jobs|certifications|skills|applications|review_packets|tags`

var (
	fromUserTable = regexp.MustCompile(`\b(FROM|JOIN)\s+(` + userTables + `)\s+(\w+)([^\n]*)`)
	placeholder   = regexp.MustCompile(`\$(\d+)`)
	// starSelect finds SELECT *, RETURNING *, alias.*, a * in a column list
	// and count(*).
	// Multiplication such as rank * 10 is allowed.
	starSelect = regexp.MustCompile(`(?i)(SELECT|RETURNING)\s+\*|\.\*|,\s*\*|\(\s*\*\s*\)|\*\s*,|\*\s+FROM`)
)

func TestSQLTypesComplete(t *testing.T) {
	if len(typeQueries) != len(Order) {
		t.Fatalf("%d type queries for %d types", len(typeQueries), len(Order))
	}
	for _, typ := range Order {
		if _, ok := typeQueries[typ]; !ok {
			t.Fatalf("no queries for %q", typ)
		}
	}
}

func TestSQLStatic(t *testing.T) {
	forbidden := []string{
		"salary", "compensation", "encrypted_data", "cost", "credential_url", "job_url",
		"document", "saving_", "location", "source", "review_packet_items",
	}

	for name, sql := range allSQL() {
		t.Run(name, func(t *testing.T) {
			lower := strings.ToLower(sql)

			if !tableFreeSQL[name] && !strings.Contains(sql, "user_id = $1") {
				t.Fatal("missing user_id = $1")
			}
			if tableFreeSQL[name] && fromUserTable.MatchString(sql) {
				t.Fatal("table free query reads a user table")
			}
			for _, f := range forbidden {
				if strings.Contains(lower, f) {
					t.Fatalf("contains forbidden %q", f)
				}
			}
			if starSelect.MatchString(sql) {
				t.Fatal("selects *; every select list must be explicit")
			}

			// Every read of a user table is scoped by its alias. A join carries
			// the check in its own ON clause.
			for _, m := range fromUserTable.FindAllStringSubmatch(sql, -1) {
				kind, table, alias, rest := m[1], m[2], m[3], m[4]
				check := alias + ".user_id = $1"
				if kind == "JOIN" && !strings.Contains(rest, check) {
					t.Fatalf("JOIN %s %s without %q in its ON clause", table, alias, check)
				}
				if !strings.Contains(sql, check) {
					t.Fatalf("%s %s is never scoped with %q", table, alias, check)
				}
			}

			// Postgres cannot infer the type of a parameter that is never
			// referenced, so placeholders must run from $1 without gaps.
			seen := map[int]bool{}
			for _, m := range placeholder.FindAllStringSubmatch(sql, -1) {
				n, _ := strconv.Atoi(m[1])
				seen[n] = true
			}
			nums := make([]int, 0, len(seen))
			for n := range seen {
				nums = append(nums, n)
			}
			sort.Ints(nums)
			for i, n := range nums {
				if n != i+1 {
					t.Fatalf("placeholders %v have a gap", nums)
				}
			}
		})
	}
}

func maxPlaceholder(sql string) int {
	max := 0
	for _, m := range placeholder.FindAllStringSubmatch(sql, -1) {
		if n, _ := strconv.Atoi(m[1]); n > max {
			max = n
		}
	}
	return max
}

// The number of arguments sent must equal the number of placeholders, or pgx
// rejects the query.
func TestSQLArgumentCounts(t *testing.T) {
	p := Parsed{Full: "'a'", Prefix: "'b':*"}
	for typ, ts := range typeQueries {
		args := ts.args(uuid.New(), p, Filters{})
		if got, want := len(args), maxPlaceholder(ts.countSQL()); got != want {
			t.Fatalf("%s count: %d args for %d placeholders", typ, got, want)
		}
		if got, want := len(args)+2, maxPlaceholder(ts.pageSQL(SortRelevance)); got != want {
			t.Fatalf("%s page: %d args for %d placeholders", typ, got, want)
		}
	}
	if got := maxPlaceholder(analysisSQL); got != 2 {
		t.Fatalf("analysis has %d placeholders, want 2", got)
	}
	if got := maxPlaceholder(lexemeSQL); got != 1 {
		t.Fatalf("lexemes has %d placeholders, want 1", got)
	}
	if got := maxPlaceholder(winTagsSQL); got != 2 {
		t.Fatalf("win tags has %d placeholders, want 2", got)
	}
}

// The ORDER BY clause comes from the two constants of the type, never from
// input: an unknown sort value gets relevance.
func TestSQLOrderConstants(t *testing.T) {
	for typ, ts := range typeQueries {
		tests := []struct {
			sort string
			want string
		}{
			{SortRelevance, ts.orderRelevance},
			{SortNewest, ts.orderNewest},
			{"id; DROP TABLE wins", ts.orderRelevance},
			{"", ts.orderRelevance},
		}
		for _, tt := range tests {
			sql := ts.pageSQL(tt.sort)
			if strings.Count(sql, "ORDER BY") != 1 || !strings.Contains(sql, tt.want+"\n"+ts.limitOffset) {
				t.Fatalf("%s sort %q: order clause is not the constant %q", typ, tt.sort, tt.want)
			}
			if strings.Contains(sql, "DROP") {
				t.Fatalf("%s: input reached the SQL", typ)
			}
		}
	}
}

// Every page query selects exactly the columns its scan reads, plus total.
func TestSQLColumnCounts(t *testing.T) {
	scanTargets := map[string]int{
		TypeWin: 5, TypeJob: 7, TypeCertification: 7, TypeSkill: 5,
		TypeApplication: 7, TypePacket: 7, TypeTag: 4,
	}
	for typ, ts := range typeQueries {
		cols := strings.Split(ts.columns, ",")
		if len(cols) != scanTargets[typ] {
			t.Fatalf("%s selects %d columns, scan reads %d", typ, len(cols), scanTargets[typ])
		}
		for _, c := range cols {
			if !strings.Contains(ts.rankColumns, strings.TrimSpace(c)) {
				t.Fatalf("%s: column %q is not in the ranked CTE", typ, c)
			}
		}
	}
}

func TestStarSelectPattern(t *testing.T) {
	tests := []struct {
		sql  string
		want bool
	}{
		{"SELECT * FROM wins", true},
		{"select *\nfrom wins", true},
		{"SELECT w.* FROM wins w", true},
		{"SELECT id, * FROM wins", true},
		{"SELECT *, id FROM wins", true},
		{"SELECT count(*) FROM hits", true},
		{"SELECT count( * ) FROM hits", true},
		{"RETURNING *", true},
		{"ORDER BY floor(rank * 10) DESC", false},
		{"SELECT count(1) FROM hits", false},
	}
	for _, tt := range tests {
		if got := starSelect.MatchString(tt.sql); got != tt.want {
			t.Errorf("starSelect(%q) = %v, want %v", tt.sql, got, tt.want)
		}
	}
}

// Postgres must stop a search statement at the same moment the handler gives
// up on it, so the server side limit cannot drift from dbTimeout.
func TestStatementTimeoutMatchesDBTimeout(t *testing.T) {
	want := "SET LOCAL statement_timeout = " + strconv.FormatInt(dbTimeout.Milliseconds(), 10)
	if statementTimeoutSQL != want {
		t.Fatalf("statementTimeoutSQL = %q, want %q", statementTimeoutSQL, want)
	}
}
