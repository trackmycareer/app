package search

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// dbTimeout bounds every database round trip. A timeout surfaces as
// context.DeadlineExceeded, which the handler turns into a 503.
const dbTimeout = 3 * time.Second

// statementTimeoutSQL makes Postgres itself stop each search statement after
// dbTimeout. The client side deadline alone only abandons the connection:
// pgx closes it, and Postgres keeps running the statement to completion. A
// user with a very large data set could then keep expensive scans running
// long after each 503, at the full rate limit. It must equal dbTimeout.
const statementTimeoutSQL = `SET LOCAL statement_timeout = 3000`

// sqlStateQueryCanceled is what Postgres reports when statement_timeout fires.
const sqlStateQueryCanceled = "57014"

// Every SQL string in this package is a constant or is assembled at package
// initialisation from constants. Nothing from a request is ever concatenated
// into SQL: Parsed.Full and Parsed.Prefix are bind parameters, and the ORDER
// BY clause is picked from two constants per type.

// queryCTE builds the combined tsquery from $2 (complete words and phrases,
// english only) and $3 (the prefix word, english or simple). An empty side
// yields the other side; both empty yields an empty query that matches
// nothing.
const queryCTE = `q AS (
    SELECT (CASE WHEN $2::text = '' THEN ''::tsquery
                 ELSE to_tsquery('english', $2::text) END)
        && (CASE WHEN $3::text = '' THEN ''::tsquery
                 ELSE to_tsquery('english', $3::text) || to_tsquery('simple', $3::text) END) AS query
)`

// analysisSQL reports how many nodes survive in the combined query. 0 means
// every word was a stop word and the search is not possible.
const analysisSQL = `SELECT numnode(
    (CASE WHEN $1::text = '' THEN ''::tsquery
          ELSE to_tsquery('english', $1::text) END)
    && (CASE WHEN $2::text = '' THEN ''::tsquery
             ELSE to_tsquery('english', $2::text) || to_tsquery('simple', $2::text) END))`

// lexemeSQL returns the english lexemes of each highlight word. A stop word
// returns an empty array.
const lexemeSQL = `SELECT u.w, tsvector_to_array(to_tsvector('english', u.w))
FROM unnest($1::text[]) AS u(w)`

// winTagsSQL loads the tags of the returned wins. Both the win and the tag
// must belong to the user.
const winTagsSQL = `SELECT wt.win_id, t.id, t.name, t.colour
FROM win_tags wt
JOIN wins w ON w.id = wt.win_id AND w.user_id = $1
JOIN tags t ON t.id = wt.tag_id AND t.user_id = $1
WHERE wt.win_id = ANY($2)
ORDER BY t.name`

// typeSQL holds the constant parts of one type's queries. hits is the CTE
// that applies the match and every filter; it exposes doc (the vector to rank
// against) and sort_date (the natural date) next to the selected columns.
type typeSQL struct {
	hits           string
	rankColumns    string // explicit select list from hits, plus what ORDER BY needs
	columns        string // explicit select list returned to Go, in scan order
	orderRelevance string
	orderNewest    string
	limitOffset    string // placeholders for LIMIT and OFFSET
	winFilters     bool   // takes $6 category and $7 tag id
}

// Wins combine their stored vector with their tag names, which a generated
// column cannot read. Parameters: $1 user, $2 Full, $3 Prefix, $4 date_from,
// $5 date_to, $6 category, $7 tag id.
const winHits = `hits AS (
    SELECT w.id, w.title, left(w.description, 20000) AS body, w.category,
           w.occurred_on AS sort_date, d.doc
    FROM wins w
    CROSS JOIN q
    LEFT JOIN LATERAL (
        SELECT string_agg(t.name, ' ') AS names
        FROM win_tags wt
        JOIN tags t ON t.id = wt.tag_id AND t.user_id = $1
        WHERE wt.win_id = w.id
    ) tg ON TRUE
    CROSS JOIN LATERAL (
        SELECT w.search_vector || search_weighted_vector(tg.names, 'C') AS doc
    ) d
    WHERE w.user_id = $1
      AND d.doc @@ q.query
      AND ($4::date IS NULL OR w.occurred_on >= $4::date)
      AND ($5::date IS NULL OR w.occurred_on <= $5::date)
      AND ($6::text IS NULL OR w.category = $6::text)
      AND ($7::uuid IS NULL OR EXISTS (
            SELECT 1 FROM win_tags wt2
            JOIN tags t2 ON t2.id = wt2.tag_id AND t2.user_id = $1
            WHERE wt2.win_id = w.id AND t2.id = $7::uuid))
)`

// A role overlaps the range when it started on or before date_to and had not
// ended before date_from.
const jobHits = `hits AS (
    SELECT j.id, j.title, j.company,
           left(j.responsibilities, 20000) AS responsibilities,
           left(j.notes, 20000) AS notes,
           j.start_date, j.end_date,
           j.start_date AS sort_date, j.search_vector AS doc
    FROM jobs j
    CROSS JOIN q
    WHERE j.user_id = $1
      AND j.search_vector @@ q.query
      AND ($5::date IS NULL OR j.start_date <= $5::date)
      AND ($4::date IS NULL OR COALESCE(j.end_date, 'infinity'::date) >= $4::date)
)`

const certHits = `hits AS (
    SELECT c.id, c.name, c.provider, c.status, c.earned_date,
           left(c.study_notes, 20000) AS study_notes,
           COALESCE(c.earned_date, (c.created_at AT TIME ZONE 'UTC')::date) AS sort_date,
           c.search_vector AS doc
    FROM certifications c
    CROSS JOIN q
    WHERE c.user_id = $1
      AND c.search_vector @@ q.query
      AND ($4::date IS NULL OR COALESCE(c.earned_date, (c.created_at AT TIME ZONE 'UTC')::date) >= $4::date)
      AND ($5::date IS NULL OR COALESCE(c.earned_date, (c.created_at AT TIME ZONE 'UTC')::date) <= $5::date)
)`

// Skills have no date, so any date filter excludes them.
const skillHits = `hits AS (
    SELECT s.id, s.name, s.category, s.proficiency,
           left(s.notes, 20000) AS notes,
           s.updated_at AS sort_date, s.search_vector AS doc
    FROM skills s
    CROSS JOIN q
    WHERE s.user_id = $1
      AND s.search_vector @@ q.query
      AND $4::date IS NULL AND $5::date IS NULL
)`

// Only title, company, status, the dates and notes are read from
// applications. Nothing else on the row is ever selected.
const applicationHits = `hits AS (
    SELECT a.id, a.title, a.company, a.status, a.applied_date,
           left(a.notes, 20000) AS notes,
           COALESCE(a.applied_date, (a.created_at AT TIME ZONE 'UTC')::date) AS sort_date,
           a.search_vector AS doc
    FROM applications a
    CROSS JOIN q
    WHERE a.user_id = $1
      AND a.search_vector @@ q.query
      AND ($4::date IS NULL OR COALESCE(a.applied_date, (a.created_at AT TIME ZONE 'UTC')::date) >= $4::date)
      AND ($5::date IS NULL OR COALESCE(a.applied_date, (a.created_at AT TIME ZONE 'UTC')::date) <= $5::date)
)`

// A packet overlaps the range when its period starts on or before date_to
// and ends on or after date_from.
const packetHits = `hits AS (
    SELECT p.id, p.title, p.role_label,
           left(p.intro, 20000) AS intro,
           left(p.goals, 20000) AS goals,
           p.period_start, p.period_end,
           p.period_end AS sort_date, p.search_vector AS doc
    FROM review_packets p
    CROSS JOIN q
    WHERE p.user_id = $1
      AND p.search_vector @@ q.query
      AND ($5::date IS NULL OR p.period_start <= $5::date)
      AND ($4::date IS NULL OR p.period_end >= $4::date)
)`

// Tags have no date, so any date filter excludes them. win_count only counts
// the user's own wins.
const tagHits = `hits AS (
    SELECT t.id, t.name, t.colour,
           (SELECT count(1) FROM win_tags wt
            JOIN wins w ON w.id = wt.win_id AND w.user_id = $1
            WHERE wt.tag_id = t.id) AS win_count,
           t.search_vector AS doc
    FROM tags t
    CROSS JOIN q
    WHERE t.user_id = $1
      AND t.search_vector @@ q.query
      AND $4::date IS NULL AND $5::date IS NULL
)`

const (
	orderRelevanceDated = `ORDER BY title_hit DESC, floor(rank * 10) DESC, sort_date DESC NULLS LAST, id DESC`
	orderNewestDated    = `ORDER BY sort_date DESC NULLS LAST, id DESC`
	orderRelevanceTag   = `ORDER BY title_hit DESC, floor(rank * 10) DESC, name ASC, id ASC`
	orderNewestTag      = `ORDER BY name ASC, id ASC`
)

var typeQueries = map[string]typeSQL{
	TypeWin: {
		hits:           winHits,
		rankColumns:    `id, title, body, category, sort_date`,
		columns:        `id, title, body, category, sort_date`,
		orderRelevance: orderRelevanceDated,
		orderNewest:    orderNewestDated,
		limitOffset:    `LIMIT $8 OFFSET $9`,
		winFilters:     true,
	},
	TypeJob: {
		hits:           jobHits,
		rankColumns:    `id, title, company, responsibilities, notes, start_date, end_date, sort_date`,
		columns:        `id, title, company, responsibilities, notes, start_date, end_date`,
		orderRelevance: orderRelevanceDated,
		orderNewest:    orderNewestDated,
		limitOffset:    `LIMIT $6 OFFSET $7`,
	},
	TypeCertification: {
		hits:           certHits,
		rankColumns:    `id, name, provider, status, earned_date, study_notes, sort_date`,
		columns:        `id, name, provider, status, earned_date, study_notes, sort_date`,
		orderRelevance: orderRelevanceDated,
		orderNewest:    orderNewestDated,
		limitOffset:    `LIMIT $6 OFFSET $7`,
	},
	TypeSkill: {
		hits:           skillHits,
		rankColumns:    `id, name, category, proficiency, notes, sort_date`,
		columns:        `id, name, category, proficiency, notes`,
		orderRelevance: orderRelevanceDated,
		orderNewest:    orderNewestDated,
		limitOffset:    `LIMIT $6 OFFSET $7`,
	},
	TypeApplication: {
		hits:           applicationHits,
		rankColumns:    `id, title, company, status, applied_date, notes, sort_date`,
		columns:        `id, title, company, status, applied_date, notes, sort_date`,
		orderRelevance: orderRelevanceDated,
		orderNewest:    orderNewestDated,
		limitOffset:    `LIMIT $6 OFFSET $7`,
	},
	TypePacket: {
		hits:           packetHits,
		rankColumns:    `id, title, role_label, intro, goals, period_start, period_end, sort_date`,
		columns:        `id, title, role_label, intro, goals, period_start, period_end`,
		orderRelevance: orderRelevanceDated,
		orderNewest:    orderNewestDated,
		limitOffset:    `LIMIT $6 OFFSET $7`,
	},
	TypeTag: {
		hits:           tagHits,
		rankColumns:    `id, name, colour, win_count`,
		columns:        `id, name, colour, win_count`,
		orderRelevance: orderRelevanceTag,
		orderNewest:    orderNewestTag,
		limitOffset:    `LIMIT $6 OFFSET $7`,
	},
}

// countSQL counts every match of a type with its filters.
func (t typeSQL) countSQL() string {
	return "WITH " + queryCTE + ",\n" + t.hits + "\nSELECT count(1) FROM hits"
}

// pageSQL ranks and pages the matches. COUNT(1) OVER () runs before LIMIT,
// so total is the full match count. title_hit is true when the whole query
// matches the weight A (title or name) lexemes alone.
func (t typeSQL) pageSQL(sort string) string {
	order := t.orderRelevance
	if sort == SortNewest {
		order = t.orderNewest
	}
	return "WITH " + queryCTE + ",\n" + t.hits + `,
ranked AS (
    SELECT ` + t.rankColumns + `,
           ts_filter(doc, '{a}') @@ query AS title_hit,
           ts_rank_cd('{0.1, 0.2, 0.4, 1.0}', doc, query, 32) AS rank,
           COUNT(1) OVER () AS total
    FROM hits CROSS JOIN q
)
SELECT ` + t.columns + `, total
FROM ranked
` + order + `
` + t.limitOffset
}

// args returns the filter parameters $1 to $5 (or $7 for wins).
func (t typeSQL) args(userID uuid.UUID, p Parsed, f Filters) []any {
	args := []any{userID, p.Full, p.Prefix, f.DateFrom, f.DateTo}
	if t.winFilters {
		args = append(args, f.Category, f.TagID)
	}
	return args
}

// Repository runs search queries over the pool. Every query is scoped to one
// user.
type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

// Palette sends the lexeme lookup, the analysis and the top 5 of every type in
// one batch.
func (r *Repository) Palette(ctx context.Context, userID uuid.UUID, p Parsed, words []string) (paletteRows, error) {
	out := paletteRows{Groups: make(map[string]pageRows, len(Order))}
	b := &pgx.Batch{}
	queueAnalysis(b, p, words, &out.Analysis)
	for _, typ := range Order {
		q := pageQuery{Type: typ, Sort: SortRelevance, Limit: 5}
		queuePage(b, userID, p, q, func(pr pageRows) { out.Groups[typ] = pr })
	}
	if err := r.send(ctx, b); err != nil {
		return paletteRows{}, err
	}
	return out, nil
}

// Counts sends the lexeme lookup, the analysis and the seven count queries in
// one batch.
func (r *Repository) Counts(ctx context.Context, userID uuid.UUID, p Parsed, f Filters, words []string) (analysis, map[string]int, error) {
	var a analysis
	counts := make(map[string]int, len(Order))
	b := &pgx.Batch{}
	queueAnalysis(b, p, words, &a)
	queueCounts(b, userID, p, f, counts)
	if err := r.send(ctx, b); err != nil {
		return analysis{}, nil, err
	}
	return a, counts, nil
}

// Page sends one page query, with the analysis and the counts when asked, in
// one batch.
func (r *Repository) Page(ctx context.Context, userID uuid.UUID, p Parsed, q pageQuery, opts pageOptions) (pageResult, error) {
	var out pageResult
	b := &pgx.Batch{}
	if opts.Analyse {
		queueAnalysis(b, p, opts.Words, &out.Analysis)
	}
	if opts.Counts {
		out.Counts = make(map[string]int, len(Order))
		queueCounts(b, userID, p, q.Filters, out.Counts)
	}
	queuePage(b, userID, p, q, func(pr pageRows) { out.Page = pr })
	if err := r.send(ctx, b); err != nil {
		return pageResult{}, err
	}
	return out, nil
}

// WinTags loads the tags of the given wins, both scoped to the user.
func (r *Repository) WinTags(ctx context.Context, userID uuid.UUID, winIDs []uuid.UUID) (map[uuid.UUID][]TagRef, error) {
	out := make(map[uuid.UUID][]TagRef, len(winIDs))
	if len(winIDs) == 0 {
		return out, nil
	}
	err := r.inTx(ctx, "loading win tags", func(ctx context.Context, tx pgx.Tx) error {
		rows, err := tx.Query(ctx, winTagsSQL, userID, winIDs)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var winID uuid.UUID
			var t TagRef
			if err := rows.Scan(&winID, &t.ID, &t.Name, &t.Colour); err != nil {
				return err
			}
			out[winID] = append(out[winID], t)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (r *Repository) send(ctx context.Context, b *pgx.Batch) error {
	return r.inTx(ctx, "running search batch", func(ctx context.Context, tx pgx.Tx) error {
		return tx.SendBatch(ctx, b).Close()
	})
}

// inTx runs fn in a read only transaction under dbTimeout, with the same limit
// set as the transaction's statement_timeout so Postgres stops the work too.
// The transaction is always rolled back: it never writes.
func (r *Repository) inTx(ctx context.Context, op string, fn func(context.Context, pgx.Tx) error) error {
	ctx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return dbError(ctx, op, err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, statementTimeoutSQL); err != nil {
		return dbError(ctx, op, err)
	}
	if err := fn(ctx, tx); err != nil {
		return dbError(ctx, op, err)
	}
	return nil
}

// dbError turns a database error into one that is safe to log. A Postgres
// error message can quote the tsquery text (for example a syntax error), and
// the search terms must never reach the logs, so only the SQLSTATE is kept.
// A fired timeout is reported as context.DeadlineExceeded.
func dbError(ctx context.Context, op string, err error) error {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) {
		return fmt.Errorf("%s: %w", op, context.DeadlineExceeded)
	}
	if errors.Is(err, context.Canceled) {
		return fmt.Errorf("%s: %w", op, context.Canceled)
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		// statement_timeout can fire a moment before the client deadline.
		if pgErr.Code == sqlStateQueryCanceled {
			return fmt.Errorf("%s: statement timeout: %w", op, context.DeadlineExceeded)
		}
		return fmt.Errorf("%s: postgres error SQLSTATE %s", op, pgErr.Code)
	}
	// Client side errors (encoding a parameter, for one) can quote values, so
	// only the error's type is kept.
	return fmt.Errorf("%s: database error %T", op, err)
}

func queueAnalysis(b *pgx.Batch, p Parsed, words []string, a *analysis) {
	a.Lexemes = make(map[string][]string, len(words))
	if words == nil {
		words = []string{}
	}
	b.Queue(lexemeSQL, words).Query(func(rows pgx.Rows) error {
		for rows.Next() {
			var w string
			var lex []string
			if err := rows.Scan(&w, &lex); err != nil {
				return err
			}
			a.Lexemes[w] = lex
		}
		return rows.Err()
	})
	b.Queue(analysisSQL, p.Full, p.Prefix).QueryRow(func(row pgx.Row) error {
		return row.Scan(&a.NumNode)
	})
}

func queueCounts(b *pgx.Batch, userID uuid.UUID, p Parsed, f Filters, counts map[string]int) {
	for _, typ := range Order {
		t := typeQueries[typ]
		b.Queue(t.countSQL(), t.args(userID, p, f)...).QueryRow(func(row pgx.Row) error {
			var n int
			if err := row.Scan(&n); err != nil {
				return err
			}
			counts[typ] = n
			return nil
		})
	}
}

func queuePage(b *pgx.Batch, userID uuid.UUID, p Parsed, q pageQuery, done func(pageRows)) {
	t := typeQueries[q.Type]
	args := append(t.args(userID, p, q.Filters), q.Limit, q.Offset)
	b.Queue(t.pageSQL(q.Sort), args...).Query(func(rows pgx.Rows) error {
		var pr pageRows
		for rows.Next() {
			row, total, err := scanHit(q.Type, rows)
			if err != nil {
				return err
			}
			pr.Total = total
			pr.Rows = append(pr.Rows, row)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		done(pr)
		return nil
	})
}

// scanHit scans one page row. The column order matches typeSQL.columns
// followed by total.
func scanHit(typ string, rows pgx.Rows) (hitRow, int, error) {
	var total int
	switch typ {
	case TypeWin:
		var r winRow
		err := rows.Scan(&r.ID, &r.Title, &r.Body, &r.Category, &r.OccurredOn, &total)
		return r, total, err
	case TypeJob:
		var r jobRow
		err := rows.Scan(&r.ID, &r.Title, &r.Company, &r.Responsibilities, &r.Notes, &r.StartDate, &r.EndDate, &total)
		return r, total, err
	case TypeCertification:
		var r certRow
		err := rows.Scan(&r.ID, &r.Name, &r.Provider, &r.Status, &r.EarnedDate, &r.StudyNotes, &r.SortDate, &total)
		return r, total, err
	case TypeSkill:
		var r skillRow
		err := rows.Scan(&r.ID, &r.Name, &r.Category, &r.Proficiency, &r.Notes, &total)
		return r, total, err
	case TypeApplication:
		var r applicationRow
		err := rows.Scan(&r.ID, &r.Title, &r.Company, &r.Status, &r.AppliedDate, &r.Notes, &r.SortDate, &total)
		return r, total, err
	case TypePacket:
		var r packetRow
		err := rows.Scan(&r.ID, &r.Title, &r.RoleLabel, &r.Intro, &r.Goals, &r.PeriodStart, &r.PeriodEnd, &total)
		return r, total, err
	case TypeTag:
		var r tagRow
		err := rows.Scan(&r.ID, &r.Name, &r.Colour, &r.WinCount, &total)
		return r, total, err
	}
	return nil, 0, fmt.Errorf("unknown search type %q", typ)
}
