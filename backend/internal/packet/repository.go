package packet

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/trackmycareer/app/pkg/types"
)

// Repository is the pgx persistence layer for packets, items and share links.
// It reads source data (wins, certifications, skills, tags) with its own
// queries that select only allow-listed columns, so study notes, skill notes
// and anything else off the list never enter memory here.
type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

// roleLabelSQL is the "Title, Company" label of a jobs row aliased j. The same
// expression produces the live label and the snapshot saved on write.
const roleLabelSQL = `j.title || ', ' || j.company`

// Deleted tags are dropped from tag_section_ids on read, keeping the order.
// The role label prefers the live role and falls back to the saved snapshot
// once the role is deleted.
const packetColumns = `p.id, p.user_id, p.title, p.period_preset, p.period_start, p.period_end,
	p.template,
	ARRAY(SELECT u.t FROM unnest(p.tag_section_ids) WITH ORDINALITY AS u(t, o)
		WHERE EXISTS (SELECT 1 FROM tags tg WHERE tg.id = u.t AND tg.user_id = p.user_id)
		ORDER BY u.o),
	p.intro, p.goals, p.document, p.created_at, p.updated_at, p.content_updated_at,
	p.role_job_id,
	COALESCE(
		(SELECT ` + roleLabelSQL + ` FROM jobs j WHERE j.id = p.role_job_id AND j.user_id = p.user_id),
		p.role_label)`

func scanPacket(row pgx.Row) (Packet, error) {
	var p Packet
	var doc []byte
	if err := row.Scan(
		&p.ID, &p.UserID, &p.Title, &p.PeriodPreset, &p.PeriodStart, &p.PeriodEnd,
		&p.Template, &p.TagSectionIDs, &p.Intro, &p.Goals, &doc,
		&p.CreatedAt, &p.UpdatedAt, &p.ContentUpdatedAt,
		&p.RoleJobID, &p.RoleLabel,
	); err != nil {
		return Packet{}, err
	}
	if err := json.Unmarshal(doc, &p.Document); err != nil {
		return Packet{}, fmt.Errorf("decoding packet document: %w", err)
	}
	return p, nil
}

func (r *Repository) ListPackets(ctx context.Context, userID uuid.UUID) ([]Packet, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT `+packetColumns+` FROM review_packets p
		WHERE p.user_id = $1 ORDER BY p.updated_at DESC, p.id`,
		userID,
	)
	if err != nil {
		return nil, fmt.Errorf("querying packets: %w", err)
	}
	defer rows.Close()

	var out []Packet
	for rows.Next() {
		p, err := scanPacket(rows)
		if err != nil {
			return nil, fmt.Errorf("scanning packet: %w", err)
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating packets: %w", err)
	}
	return out, nil
}

func (r *Repository) GetPacket(ctx context.Context, userID, id uuid.UUID) (Packet, error) {
	p, err := scanPacket(r.pool.QueryRow(ctx,
		`SELECT `+packetColumns+` FROM review_packets p WHERE p.id = $1 AND p.user_id = $2`,
		id, userID,
	))
	if errors.Is(err, pgx.ErrNoRows) {
		return Packet{}, ErrNotFound
	}
	if err != nil {
		return Packet{}, fmt.Errorf("querying packet: %w", err)
	}
	return p, nil
}

func (r *Repository) PacketExists(ctx context.Context, userID, id uuid.UUID) (bool, error) {
	var ok bool
	err := r.pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM review_packets WHERE id = $1 AND user_id = $2)`,
		id, userID,
	).Scan(&ok)
	if err != nil {
		return false, fmt.Errorf("checking packet: %w", err)
	}
	return ok, nil
}

func (r *Repository) CountPackets(ctx context.Context, userID uuid.UUID) (int, error) {
	var n int
	err := r.pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM review_packets WHERE user_id = $1`, userID,
	).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("counting packets: %w", err)
	}
	return n, nil
}

func (r *Repository) ListItems(ctx context.Context, userID uuid.UUID, packetIDs []uuid.UUID) (map[uuid.UUID][]Item, error) {
	out := make(map[uuid.UUID][]Item, len(packetIDs))
	if len(packetIDs) == 0 {
		return out, nil
	}
	rows, err := r.pool.Query(ctx,
		`SELECT id, packet_id, source_type, source_id, included, highlight_rank, note, content
		FROM review_packet_items
		WHERE user_id = $1 AND packet_id = ANY($2)
		ORDER BY packet_id, source_type, source_id`,
		userID, packetIDs,
	)
	if err != nil {
		return nil, fmt.Errorf("querying packet items: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var it Item
		var packetID uuid.UUID
		var content []byte
		if err := rows.Scan(
			&it.ID, &packetID, &it.SourceType, &it.SourceID, &it.Included,
			&it.HighlightRank, &it.Note, &content,
		); err != nil {
			return nil, fmt.Errorf("scanning packet item: %w", err)
		}
		if err := decodeContent(&it, content); err != nil {
			return nil, err
		}
		out[packetID] = append(out[packetID], it)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating packet items: %w", err)
	}
	return out, nil
}

func decodeContent(it *Item, raw []byte) error {
	var err error
	switch it.SourceType {
	case TypeWin:
		it.Win = &WinContent{}
		err = json.Unmarshal(raw, it.Win)
		if it.Win.Tags == nil {
			it.Win.Tags = []TagRef{}
		}
	case TypeCertification:
		it.Cert = &CertContent{}
		err = json.Unmarshal(raw, it.Cert)
	case TypeSkill:
		it.Skill = &SkillContent{}
		err = json.Unmarshal(raw, it.Skill)
		if it.Skill.Evidence == nil {
			it.Skill.Evidence = []EvidenceRef{}
		}
	default:
		return fmt.Errorf("unknown packet item source type %q", it.SourceType)
	}
	if err != nil {
		return fmt.Errorf("decoding packet item content: %w", err)
	}
	return nil
}

func encodeContent(it Item) ([]byte, error) {
	var v any
	switch it.SourceType {
	case TypeWin:
		v = it.Win
	case TypeCertification:
		v = it.Cert
	case TypeSkill:
		v = it.Skill
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("encoding packet item content: %w", err)
	}
	return b, nil
}

func (r *Repository) AddedWinCounts(ctx context.Context, userID uuid.UUID, packetIDs []uuid.UUID) (map[uuid.UUID]int, error) {
	out := make(map[uuid.UUID]int, len(packetIDs))
	if len(packetIDs) == 0 {
		return out, nil
	}
	// A packet limited to a role only counts that role's wins. When the role
	// was deleted (role_job_id NULL, snapshot kept) the equality never holds,
	// so nothing counts rather than every win in the period.
	rows, err := r.pool.Query(ctx,
		`SELECT p.id, COUNT(w.id)
		FROM review_packets p
		JOIN wins w ON w.user_id = p.user_id
			AND w.occurred_on BETWEEN p.period_start AND p.period_end
		WHERE p.user_id = $1 AND p.id = ANY($2)
			AND ((p.role_job_id IS NULL AND p.role_label IS NULL) OR w.job_id = p.role_job_id)
			AND NOT EXISTS (
				SELECT 1 FROM review_packet_items i
				WHERE i.packet_id = p.id AND i.source_type = 'win' AND i.source_id = w.id
			)
		GROUP BY p.id`,
		userID, packetIDs,
	)
	if err != nil {
		return nil, fmt.Errorf("counting added wins: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var id uuid.UUID
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			return nil, fmt.Errorf("scanning added wins: %w", err)
		}
		out[id] = n
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating added wins: %w", err)
	}
	return out, nil
}

func (r *Repository) LinkStats(ctx context.Context, userID uuid.UUID, packetIDs []uuid.UUID, now time.Time) (map[uuid.UUID]linkStats, error) {
	out := make(map[uuid.UUID]linkStats, len(packetIDs))
	if len(packetIDs) == 0 {
		return out, nil
	}
	rows, err := r.pool.Query(ctx,
		`SELECT packet_id,
			COUNT(*) FILTER (WHERE revoked_at IS NULL AND expires_at > $3),
			COUNT(*) FILTER (WHERE revoked_at IS NULL AND expires_at <= $3),
			COUNT(*) FILTER (WHERE revoked_at IS NOT NULL),
			COALESCE(BOOL_OR(revoked_at IS NULL AND expires_at > $3 AND open_count > 0), FALSE)
		FROM packet_share_links
		WHERE user_id = $1 AND packet_id = ANY($2)
		GROUP BY packet_id`,
		userID, packetIDs, now,
	)
	if err != nil {
		return nil, fmt.Errorf("querying link stats: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var id uuid.UUID
		var st linkStats
		if err := rows.Scan(&id, &st.Counts.Active, &st.Counts.Expired, &st.Counts.Revoked, &st.AnyActiveOpened); err != nil {
			return nil, fmt.Errorf("scanning link stats: %w", err)
		}
		out[id] = st
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating link stats: %w", err)
	}
	return out, nil
}

/* --------------------------------- sources ------------------------------- */

func (r *Repository) CurrentSources(ctx context.Context, userID uuid.UUID, winIDs, certIDs, skillIDs []uuid.UUID) (CurrentSources, error) {
	cur := CurrentSources{
		Wins:     map[uuid.UUID]WinContent{},
		Certs:    map[uuid.UUID]CertContent{},
		Skills:   map[uuid.UUID]SkillContent{},
		WinRoles: map[uuid.UUID]uuid.UUID{},
	}

	if len(winIDs) > 0 {
		wins, err := r.queryWins(ctx,
			`SELECT id, title, description, occurred_on, category, job_id FROM wins
			WHERE user_id = $1 AND id = ANY($2)`,
			userID, winIDs,
		)
		if err != nil {
			return cur, err
		}
		for _, w := range wins {
			tags := make([]TagRef, 0, len(w.Tags))
			for _, t := range w.Tags {
				tags = append(tags, TagRef{ID: t.ID, Name: t.Name})
			}
			cur.Wins[w.ID] = WinContent{
				Title: w.Title, Description: w.Description, OccurredOn: w.OccurredOn,
				Category: w.Category, Tags: tags,
			}
			if w.jobID != nil {
				cur.WinRoles[w.ID] = *w.jobID
			}
		}
	}

	if len(certIDs) > 0 {
		certs, err := r.queryCerts(ctx,
			`SELECT id, name, provider, status, earned_date FROM certifications
			WHERE user_id = $1 AND id = ANY($2)`,
			userID, certIDs,
		)
		if err != nil {
			return cur, err
		}
		for _, c := range certs {
			cur.Certs[c.ID] = CertContent{Name: c.Name, Provider: c.Provider, Status: c.Status, EarnedDate: c.EarnedDate}
		}
	}

	if len(skillIDs) > 0 {
		skills, err := r.querySkills(ctx,
			`SELECT s.id, s.name, e.evidence_type, e.evidence_id
			FROM skills s
			LEFT JOIN skill_evidence e ON e.skill_id = s.id
				AND e.evidence_type IN ('win', 'certification')
			WHERE s.user_id = $1 AND s.id = ANY($2)
			ORDER BY s.id, e.created_at, e.id`,
			userID, skillIDs,
		)
		if err != nil {
			return cur, err
		}
		for _, sk := range skills {
			cur.Skills[sk.ID] = SkillContent{Name: sk.Name, Evidence: sk.Evidence}
		}
	}
	return cur, nil
}

// queryWins runs a win query (id, title, description, occurred_on, category,
// job_id) whose first argument is the user id, then loads tags for the results.
func (r *Repository) queryWins(ctx context.Context, query string, args ...any) ([]SourceWin, error) {
	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("querying wins: %w", err)
	}
	defer rows.Close()

	var wins []SourceWin
	var ids []uuid.UUID
	for rows.Next() {
		var w SourceWin
		if err := rows.Scan(&w.ID, &w.Title, &w.Description, &w.OccurredOn, &w.Category, &w.jobID); err != nil {
			return nil, fmt.Errorf("scanning win: %w", err)
		}
		w.Tags = []SourceTag{}
		wins = append(wins, w)
		ids = append(ids, w.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating wins: %w", err)
	}
	if len(ids) == 0 {
		return wins, nil
	}

	tagRows, err := r.pool.Query(ctx,
		`SELECT wt.win_id, t.id, t.name, t.colour
		FROM win_tags wt JOIN tags t ON t.id = wt.tag_id
		WHERE t.user_id = $1 AND wt.win_id = ANY($2)
		ORDER BY t.name, t.id`,
		args[0], ids,
	)
	if err != nil {
		return nil, fmt.Errorf("querying win tags: %w", err)
	}
	defer tagRows.Close()

	index := make(map[uuid.UUID]int, len(wins))
	for i, w := range wins {
		index[w.ID] = i
	}
	for tagRows.Next() {
		var winID uuid.UUID
		var t SourceTag
		if err := tagRows.Scan(&winID, &t.ID, &t.Name, &t.Colour); err != nil {
			return nil, fmt.Errorf("scanning win tag: %w", err)
		}
		if i, ok := index[winID]; ok {
			wins[i].Tags = append(wins[i].Tags, t)
		}
	}
	if err := tagRows.Err(); err != nil {
		return nil, fmt.Errorf("iterating win tags: %w", err)
	}
	return wins, nil
}

func (r *Repository) queryCerts(ctx context.Context, query string, args ...any) ([]SourceCert, error) {
	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("querying certifications: %w", err)
	}
	defer rows.Close()

	var certs []SourceCert
	for rows.Next() {
		var c SourceCert
		var earned *time.Time
		if err := rows.Scan(&c.ID, &c.Name, &c.Provider, &c.Status, &earned); err != nil {
			return nil, fmt.Errorf("scanning certification: %w", err)
		}
		c.EarnedDate = datePtr(earned)
		certs = append(certs, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating certifications: %w", err)
	}
	return certs, nil
}

// querySkills runs a query returning (skill id, name, evidence type, evidence
// id) rows ordered by skill, with NULL evidence for skills that have none.
func (r *Repository) querySkills(ctx context.Context, query string, args ...any) ([]SourceSkill, error) {
	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("querying skills: %w", err)
	}
	defer rows.Close()

	var skills []SourceSkill
	for rows.Next() {
		var id uuid.UUID
		var name string
		var evType *string
		var evID *uuid.UUID
		if err := rows.Scan(&id, &name, &evType, &evID); err != nil {
			return nil, fmt.Errorf("scanning skill: %w", err)
		}
		if len(skills) == 0 || skills[len(skills)-1].ID != id {
			skills = append(skills, SourceSkill{ID: id, Name: name, Evidence: []EvidenceRef{}})
		}
		if evType != nil && evID != nil {
			last := &skills[len(skills)-1]
			last.Evidence = append(last.Evidence, EvidenceRef{SourceType: *evType, SourceID: *evID})
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating skills: %w", err)
	}
	return skills, nil
}

func datePtr(t *time.Time) *types.Date {
	if t == nil {
		return nil
	}
	d := types.NewDate(*t)
	return &d
}

func (r *Repository) TagNames(ctx context.Context, userID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	out := make(map[uuid.UUID]string, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := r.pool.Query(ctx,
		`SELECT id, name FROM tags WHERE user_id = $1 AND id = ANY($2)`,
		userID, ids,
	)
	if err != nil {
		return nil, fmt.Errorf("querying tags: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var id uuid.UUID
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, fmt.Errorf("scanning tag: %w", err)
		}
		out[id] = name
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating tags: %w", err)
	}
	return out, nil
}

func (r *Repository) UserName(ctx context.Context, userID uuid.UUID) (string, error) {
	var name string
	if err := r.pool.QueryRow(ctx, `SELECT name FROM users WHERE id = $1`, userID).Scan(&name); err != nil {
		return "", fmt.Errorf("querying user name: %w", err)
	}
	return name, nil
}

// SourceWindow loads the builder source. A non-nil roleID limits wins, and so
// the skills derived from them, to that role; it must be one of the user's
// roles, else ErrRoleNotFound. Certifications are never limited.
func (r *Repository) SourceWindow(ctx context.Context, userID uuid.UUID, from, to types.Date, roleID *uuid.UUID, winLimit int) (sourceRows, error) {
	var out sourceRows

	if roleID != nil {
		var ok bool
		if err := r.pool.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM jobs WHERE id = $1 AND user_id = $2)`,
			*roleID, userID,
		).Scan(&ok); err != nil {
			return out, fmt.Errorf("checking role: %w", err)
		}
		if !ok {
			return out, ErrRoleNotFound
		}
	}

	wins, err := r.queryWins(ctx,
		`SELECT id, title, description, occurred_on, category, job_id FROM wins
		WHERE user_id = $1 AND occurred_on BETWEEN $2 AND $3
			AND ($5::uuid IS NULL OR job_id = $5::uuid)
		ORDER BY occurred_on DESC, id
		LIMIT $4`,
		userID, from.Time, to.Time, winLimit, roleID,
	)
	if err != nil {
		return out, err
	}
	out.Wins = wins

	certs, err := r.queryCerts(ctx,
		`SELECT id, name, provider, status, earned_date FROM certifications
		WHERE user_id = $1 AND (
			(status IN ('passed', 'expired') AND earned_date BETWEEN $2 AND $3)
			OR status IN ('planning', 'studying', 'scheduled')
		)
		ORDER BY earned_date DESC NULLS LAST, name, id`,
		userID, from.Time, to.Time,
	)
	if err != nil {
		return out, err
	}
	out.Certs = certs

	winIDs := make([]uuid.UUID, 0, len(wins))
	for _, w := range wins {
		winIDs = append(winIDs, w.ID)
	}
	certIDs := make([]uuid.UUID, 0, len(certs))
	for _, c := range certs {
		certIDs = append(certIDs, c.ID)
	}
	if len(winIDs)+len(certIDs) > 0 {
		skills, err := r.querySkills(ctx,
			`SELECT s.id, s.name, e.evidence_type, e.evidence_id
			FROM skills s
			JOIN skill_evidence e ON e.skill_id = s.id
			WHERE s.user_id = $1 AND (
				(e.evidence_type = 'win' AND e.evidence_id = ANY($2))
				OR (e.evidence_type = 'certification' AND e.evidence_id = ANY($3))
			)
			ORDER BY s.name, s.id, e.created_at, e.id`,
			userID, winIDs, certIDs,
		)
		if err != nil {
			return out, err
		}
		out.Skills = skills
	}

	if err := r.pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM wins
		WHERE user_id = $1 AND occurred_on BETWEEN $2 AND $3 AND job_id IS NULL`,
		userID, from.Time, to.Time,
	).Scan(&out.UnlinkedWinCount); err != nil {
		return out, fmt.Errorf("counting unlinked wins: %w", err)
	}

	// Limited by role like the wins, so the hint never points at a win the
	// filtered builder would not show.
	var latest *time.Time
	if err := r.pool.QueryRow(ctx,
		`SELECT MAX(occurred_on) FROM wins
		WHERE user_id = $1 AND occurred_on < $2 AND ($3::uuid IS NULL OR job_id = $3::uuid)`,
		userID, from.Time, roleID,
	).Scan(&latest); err != nil {
		return out, fmt.Errorf("querying latest earlier win: %w", err)
	}
	out.LatestWinBefore = datePtr(latest)
	return out, nil
}

/* --------------------------------- writes -------------------------------- */

func (r *Repository) CreatePacket(ctx context.Context, p *Packet, items []Item) error {
	doc, err := json.Marshal(p.Document)
	if err != nil {
		return fmt.Errorf("encoding packet document: %w", err)
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("beginning transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// The role guard and label snapshot read jobs in the same statement as the
	// insert, so a role cannot be swapped or another user's role linked in
	// between. No row back means the guard failed.
	err = tx.QueryRow(ctx,
		`INSERT INTO review_packets
			(id, user_id, title, period_preset, period_start, period_end, template,
			 tag_section_ids, intro, goals, document, role_job_id, role_label)
		SELECT $1::uuid, $2::uuid, $3::text, $4::text, $5::date, $6::date, $7::text,
			$8::uuid[], $9::text, $10::text, $11::jsonb, $12::uuid,
			(SELECT `+roleLabelSQL+` FROM jobs j WHERE j.id = $12::uuid AND j.user_id = $2::uuid)
		WHERE `+roleGuardSQL+`
		RETURNING created_at, updated_at`,
		p.ID, p.UserID, p.Title, p.PeriodPreset, p.PeriodStart.Time, p.PeriodEnd.Time, p.Template,
		p.TagSectionIDs, p.Intro, p.Goals, doc, p.RoleJobID,
	).Scan(&p.CreatedAt, &p.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) || isRoleFKViolation(err) {
		return ErrRoleNotFound
	}
	if err != nil {
		return fmt.Errorf("inserting packet: %w", err)
	}
	if err := insertItems(ctx, tx, p.ID, p.UserID, items); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("committing packet: %w", err)
	}
	return nil
}

func (r *Repository) UpdatePacket(ctx context.Context, p *Packet, items []Item) error {
	doc, err := json.Marshal(p.Document)
	if err != nil {
		return fmt.Errorf("encoding packet document: %w", err)
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("beginning transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// As on create, the role guard and snapshot share the statement. A NULL
	// role clears both columns, which is how a deleted role's limit is lifted.
	err = tx.QueryRow(ctx,
		`UPDATE review_packets SET
			title = $3, period_preset = $4, period_start = $5, period_end = $6, template = $7,
			tag_section_ids = $8, intro = $9, goals = $10, document = $11,
			role_job_id = $12::uuid,
			role_label = (SELECT `+roleLabelSQL+` FROM jobs j WHERE j.id = $12::uuid AND j.user_id = $2::uuid),
			updated_at = NOW(), content_updated_at = NOW()
		WHERE id = $1 AND user_id = $2 AND `+roleGuardSQL+`
		RETURNING updated_at, content_updated_at`,
		p.ID, p.UserID, p.Title, p.PeriodPreset, p.PeriodStart.Time, p.PeriodEnd.Time, p.Template,
		p.TagSectionIDs, p.Intro, p.Goals, doc, p.RoleJobID,
	).Scan(&p.UpdatedAt, &p.ContentUpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return missingPacketOrRole(ctx, tx, p)
	}
	if isRoleFKViolation(err) {
		return ErrRoleNotFound
	}
	if err != nil {
		return fmt.Errorf("updating packet: %w", err)
	}

	// Replace the curation wholesale. Item ids are carried over by the service,
	// and deleting first avoids transient clashes on the unique highlight rank.
	if _, err := tx.Exec(ctx,
		`DELETE FROM review_packet_items WHERE packet_id = $1 AND user_id = $2`,
		p.ID, p.UserID,
	); err != nil {
		return fmt.Errorf("clearing packet items: %w", err)
	}
	if err := insertItems(ctx, tx, p.ID, p.UserID, items); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("committing packet: %w", err)
	}
	return nil
}

// roleGuardSQL passes when $12 is NULL or one of $2's roles.
const roleGuardSQL = `($12::uuid IS NULL OR EXISTS (SELECT 1 FROM jobs WHERE id = $12::uuid AND user_id = $2::uuid))`

// roleFKConstraint is the default name Postgres gives the role_job_id foreign
// key added in migration 020.
const roleFKConstraint = "review_packets_role_job_id_fkey"

// isRoleFKViolation reports a role deleted after the guard read it but before
// the foreign key check ran. The guard passed on a snapshot that is now stale,
// so the outcome is the same as an unknown role.
func isRoleFKViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23503" && pgErr.ConstraintName == roleFKConstraint
}

// missingPacketOrRole tells apart the two reasons a guarded update matched no
// row, so a bad role is a validation error rather than a 404.
func missingPacketOrRole(ctx context.Context, tx pgx.Tx, p *Packet) error {
	if p.RoleJobID == nil {
		return ErrNotFound
	}
	var exists bool
	if err := tx.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM review_packets WHERE id = $1 AND user_id = $2)`,
		p.ID, p.UserID,
	).Scan(&exists); err != nil {
		return fmt.Errorf("checking packet: %w", err)
	}
	if exists {
		return ErrRoleNotFound
	}
	return ErrNotFound
}

func insertItems(ctx context.Context, tx pgx.Tx, packetID, userID uuid.UUID, items []Item) error {
	if len(items) == 0 {
		return nil
	}
	batch := &pgx.Batch{}
	for _, it := range items {
		content, err := encodeContent(it)
		if err != nil {
			return err
		}
		batch.Queue(
			`INSERT INTO review_packet_items
				(id, packet_id, user_id, source_type, source_id, included, highlight_rank, note, content)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
			it.ID, packetID, userID, it.SourceType, it.SourceID, it.Included, it.HighlightRank, it.Note, content,
		)
	}
	br := tx.SendBatch(ctx, batch)
	for range items {
		if _, err := br.Exec(); err != nil {
			_ = br.Close()
			return fmt.Errorf("inserting packet item: %w", err)
		}
	}
	if err := br.Close(); err != nil {
		return fmt.Errorf("closing item batch: %w", err)
	}
	return nil
}

// DeletePacket removes the packet; items and share links cascade in the same
// statement, so every link stops working at once.
func (r *Repository) DeletePacket(ctx context.Context, userID, id uuid.UUID) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM review_packets WHERE id = $1 AND user_id = $2`, id, userID)
	if err != nil {
		return fmt.Errorf("deleting packet: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

/* ---------------------------------- links -------------------------------- */

const linkColumns = `id, packet_id, user_id, label, created_at, expires_at, revoked_at,
	first_opened_at, last_opened_at, open_count`

func scanLink(row pgx.Row) (Link, error) {
	var l Link
	err := row.Scan(&l.ID, &l.PacketID, &l.UserID, &l.Label, &l.CreatedAt, &l.ExpiresAt, &l.RevokedAt,
		&l.FirstOpenedAt, &l.LastOpenedAt, &l.OpenCount)
	return l, err
}

func (r *Repository) ListLinks(ctx context.Context, userID, packetID uuid.UUID) ([]Link, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT `+linkColumns+` FROM packet_share_links
		WHERE user_id = $1 AND packet_id = $2
		ORDER BY created_at DESC, id`,
		userID, packetID,
	)
	if err != nil {
		return nil, fmt.Errorf("querying share links: %w", err)
	}
	defer rows.Close()

	var out []Link
	for rows.Next() {
		l, err := scanLink(rows)
		if err != nil {
			return nil, fmt.Errorf("scanning share link: %w", err)
		}
		out = append(out, l)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating share links: %w", err)
	}
	return out, nil
}

func (r *Repository) CountActiveLinks(ctx context.Context, userID, packetID uuid.UUID, now time.Time) (int, error) {
	var n int
	err := r.pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM packet_share_links
		WHERE user_id = $1 AND packet_id = $2 AND revoked_at IS NULL AND expires_at > $3`,
		userID, packetID, now,
	).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("counting share links: %w", err)
	}
	return n, nil
}

// CreateLink inserts only when the packet belongs to the user, as a second
// line of defence behind the service's ownership check.
func (r *Repository) CreateLink(ctx context.Context, l *Link, tokenHash []byte) error {
	tag, err := r.pool.Exec(ctx,
		`INSERT INTO packet_share_links (id, packet_id, user_id, label, token_hash, created_at, expires_at)
		SELECT $1::uuid, $2::uuid, $3::uuid, $4::text, $5::bytea, $6::timestamptz, $7::timestamptz
		WHERE EXISTS (SELECT 1 FROM review_packets WHERE id = $2::uuid AND user_id = $3::uuid)`,
		l.ID, l.PacketID, l.UserID, l.Label, tokenHash, l.CreatedAt, l.ExpiresAt,
	)
	if err != nil {
		return fmt.Errorf("inserting share link: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *Repository) GetLink(ctx context.Context, userID, packetID, linkID uuid.UUID) (Link, error) {
	l, err := scanLink(r.pool.QueryRow(ctx,
		`SELECT `+linkColumns+` FROM packet_share_links
		WHERE id = $1 AND packet_id = $2 AND user_id = $3`,
		linkID, packetID, userID,
	))
	if errors.Is(err, pgx.ErrNoRows) {
		return Link{}, ErrNotFound
	}
	if err != nil {
		return Link{}, fmt.Errorf("querying share link: %w", err)
	}
	return l, nil
}

func (r *Repository) SetLinkExpiry(ctx context.Context, userID, packetID, linkID uuid.UUID, expiresAt time.Time) (Link, error) {
	l, err := scanLink(r.pool.QueryRow(ctx,
		`UPDATE packet_share_links SET expires_at = $4
		WHERE id = $1 AND packet_id = $2 AND user_id = $3 AND revoked_at IS NULL
		RETURNING `+linkColumns,
		linkID, packetID, userID, expiresAt,
	))
	if errors.Is(err, pgx.ErrNoRows) {
		return Link{}, ErrNotFound
	}
	if err != nil {
		return Link{}, fmt.Errorf("extending share link: %w", err)
	}
	return l, nil
}

func (r *Repository) RevokeLink(ctx context.Context, userID, packetID, linkID uuid.UUID, now time.Time) (Link, error) {
	l, err := scanLink(r.pool.QueryRow(ctx,
		`UPDATE packet_share_links SET revoked_at = COALESCE(revoked_at, $4)
		WHERE id = $1 AND packet_id = $2 AND user_id = $3
		RETURNING `+linkColumns,
		linkID, packetID, userID, now,
	))
	if errors.Is(err, pgx.ErrNoRows) {
		return Link{}, ErrNotFound
	}
	if err != nil {
		return Link{}, fmt.Errorf("revoking share link: %w", err)
	}
	return l, nil
}

// FindLinkByHash returns only active links, so expired and revoked tokens miss
// the index exactly as unknown ones do and never load the document.
func (r *Repository) FindLinkByHash(ctx context.Context, tokenHash []byte, now time.Time) (SharedLink, error) {
	var l SharedLink
	var doc []byte
	err := r.pool.QueryRow(ctx,
		`SELECT l.id, l.user_id, l.expires_at, l.revoked_at, p.document
		FROM packet_share_links l
		JOIN review_packets p ON p.id = l.packet_id AND p.user_id = l.user_id
		WHERE l.token_hash = $1 AND l.revoked_at IS NULL AND l.expires_at > $2`,
		tokenHash, now,
	).Scan(&l.LinkID, &l.OwnerID, &l.ExpiresAt, &l.RevokedAt, &doc)
	if errors.Is(err, pgx.ErrNoRows) {
		return SharedLink{}, ErrNotFound
	}
	if err != nil {
		return SharedLink{}, fmt.Errorf("querying share link: %w", err)
	}
	// Decoding into Document re-applies the allow list on the way out.
	if err := json.Unmarshal(doc, &l.Document); err != nil {
		return SharedLink{}, fmt.Errorf("decoding shared document: %w", err)
	}
	return l, nil
}

// RecordOpen is guarded in SQL as well as in the service, so a link revoked or
// expired between the lookup and this update is never counted.
func (r *Repository) RecordOpen(ctx context.Context, linkID uuid.UUID, now time.Time) error {
	_, err := r.pool.Exec(ctx,
		`UPDATE packet_share_links SET
			open_count = open_count + 1,
			first_opened_at = COALESCE(first_opened_at, $2),
			last_opened_at = $2
		WHERE id = $1 AND revoked_at IS NULL AND expires_at > $2`,
		linkID, now,
	)
	if err != nil {
		return fmt.Errorf("recording share link open: %w", err)
	}
	return nil
}
