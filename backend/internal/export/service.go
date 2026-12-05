package export

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/trackmycareer/app/internal/mfa/crypto"
	"github.com/trackmycareer/app/pkg/types"
)

// ExportData represents the full user data export.
type ExportData struct {
	ExportedAt     time.Time      `json:"exported_at"`
	User           exportUser     `json:"user"`
	Wins           []exportWin    `json:"wins"`
	Jobs           []exportJob    `json:"jobs"`
	Certifications []exportCert   `json:"certifications"`
	Skills         []exportSkill  `json:"skills"`
	Tags           []exportTag    `json:"tags"`
	Compensation   []exportComp   `json:"compensation"`
	ReviewPackets  []exportPacket `json:"review_packets"`
	// WeeklyPrompt is omitted when the user has never touched the setting.
	WeeklyPrompt *exportWeeklyPrompt `json:"weekly_prompt,omitempty"`
}

type exportUser struct {
	Name     string  `json:"name"`
	Email    string  `json:"email"`
	Timezone *string `json:"timezone,omitempty"`
}

type exportWeeklyPrompt struct {
	Enabled  bool       `json:"enabled"`
	Weekday  int        `json:"weekday"`
	Slot     string     `json:"slot"`
	PausedAt *time.Time `json:"paused_at,omitempty"`
}

type exportTag struct {
	ID     uuid.UUID `json:"id"`
	Name   string    `json:"name"`
	Colour string    `json:"colour"`
}

type exportWin struct {
	Title          string         `json:"title"`
	Description    *string        `json:"description,omitempty"`
	OccurredOn     types.Date     `json:"occurred_on"`
	Category       string         `json:"category"`
	Tags           []string       `json:"tags"`
	Role           *exportWinRole `json:"role,omitempty"`
	SavingMinor    *int64         `json:"saving_minor,omitempty"`
	SavingCurrency *string        `json:"saving_currency,omitempty"`
	SavingPeriod   *string        `json:"saving_period,omitempty"`
}

// exportWinRole names the role a win is linked to. Roles carry no stable
// identifier in the export, so title and company are what tie the two together.
type exportWinRole struct {
	Title   string `json:"title"`
	Company string `json:"company"`
}

type exportJob struct {
	Company          string      `json:"company"`
	Title            string      `json:"title"`
	StartDate        types.Date  `json:"start_date"`
	EndDate          *types.Date `json:"end_date,omitempty"`
	EmploymentType   string      `json:"employment_type"`
	Location         *string     `json:"location,omitempty"`
	WorkMode         string      `json:"work_mode"`
	Responsibilities *string     `json:"responsibilities,omitempty"`
	ReviewReminders  bool        `json:"review_reminders"`
	ReviewMonths     []int       `json:"review_months"`
	ReviewNextDate   *types.Date `json:"review_next_date,omitempty"`
}

type exportCert struct {
	Name          string      `json:"name"`
	Provider      string      `json:"provider"`
	Status        string      `json:"status"`
	EarnedDate    *types.Date `json:"earned_date,omitempty"`
	ExpiryDate    *types.Date `json:"expiry_date,omitempty"`
	CredentialURL *string     `json:"credential_url,omitempty"`
}

type exportSkill struct {
	Name        string  `json:"name"`
	Category    *string `json:"category,omitempty"`
	Proficiency int     `json:"proficiency"`
	Notes       *string `json:"notes,omitempty"`
}

// exportComp is a compensation entry in the JSON export. Amounts are in minor
// units (for example pennies). This appears only in the JSON export, never in the
// Markdown CV, which is the artefact users commonly share.
type exportComp struct {
	Company       string     `json:"company"`
	Title         string     `json:"title"`
	EffectiveDate types.Date `json:"effective_date"`
	Currency      string     `json:"currency"`
	PayBasis      string     `json:"pay_basis"`
	Base          int64      `json:"base"`
	Bonus         int64      `json:"bonus"`
	Equity        int64      `json:"equity"`
	Other         int64      `json:"other"`
	Note          *string    `json:"note,omitempty"`
}

// exportPacket is a review packet in the JSON export. The intro, goals and
// per item notes exist nowhere else, so they are exported in full. Document
// and item content are the stored snapshots, passed through unchanged.
type exportPacket struct {
	Title        string     `json:"title"`
	PeriodPreset string     `json:"period_preset"`
	PeriodStart  types.Date `json:"period_start"`
	PeriodEnd    types.Date `json:"period_end"`
	Template     string     `json:"template"`
	// RoleLabel names the role the packet is limited to ("Title, Company"),
	// the saved snapshot once the role is deleted. Roles carry no stable
	// identifier in the export, as for wins.
	RoleLabel   *string            `json:"role_label,omitempty"`
	RoleDeleted bool               `json:"role_deleted,omitempty"`
	Intro       string             `json:"intro"`
	Goals       string             `json:"goals"`
	CreatedAt   time.Time          `json:"created_at"`
	UpdatedAt   time.Time          `json:"updated_at"`
	Document    json.RawMessage    `json:"document"`
	Items       []exportPacketItem `json:"items"`
	ShareLinks  []exportShareLink  `json:"share_links"`
}

type exportPacketItem struct {
	SourceType    string          `json:"source_type"`
	Included      bool            `json:"included"`
	HighlightRank *int            `json:"highlight_rank,omitempty"`
	Note          *string         `json:"note,omitempty"`
	Content       json.RawMessage `json:"content"`
}

// exportShareLink deliberately has no token or token hash: a share link's
// secret is shown once on creation and must never leave the database again.
type exportShareLink struct {
	Label         string     `json:"label"`
	CreatedAt     time.Time  `json:"created_at"`
	ExpiresAt     time.Time  `json:"expires_at"`
	RevokedAt     *time.Time `json:"revoked_at,omitempty"`
	FirstOpenedAt *time.Time `json:"first_opened_at,omitempty"`
	LastOpenedAt  *time.Time `json:"last_opened_at,omitempty"`
	OpenCount     int        `json:"open_count"`
}

// Service provides data export operations.
type Service struct {
	pool      *pgxpool.Pool
	encryptor *crypto.Encryptor
}

// NewService creates a new export service. The encryptor decrypts compensation
// amounts for the JSON export and may be nil, in which case compensation is
// omitted (compensation is gated on the same key as MFA).
func NewService(pool *pgxpool.Pool, encryptor *crypto.Encryptor) *Service {
	return &Service{pool: pool, encryptor: encryptor}
}

// ExportJSON fetches all user data and returns it as a structured export.
func (s *Service) ExportJSON(ctx context.Context, userID uuid.UUID) (ExportData, error) {
	return s.collect(ctx, userID, false)
}

// collect gathers the export data. The Markdown export renders neither
// compensation nor packet documents, items or links, so forMarkdown skips
// decrypting the former and loads only the packet fields the Markdown shows.
func (s *Service) collect(ctx context.Context, userID uuid.UUID, forMarkdown bool) (ExportData, error) {
	data := ExportData{
		ExportedAt: time.Now().UTC(),
	}

	// Fetch user info
	err := s.pool.QueryRow(ctx,
		`SELECT name, email, timezone FROM users WHERE id = $1`, userID,
	).Scan(&data.User.Name, &data.User.Email, &data.User.Timezone)
	if err != nil {
		return ExportData{}, fmt.Errorf("fetching user for export: %w", err)
	}

	// Fetch tags
	tagRows, err := s.pool.Query(ctx,
		`SELECT id, name, colour FROM tags WHERE user_id = $1 ORDER BY name`, userID)
	if err != nil {
		return ExportData{}, fmt.Errorf("fetching tags for export: %w", err)
	}
	defer tagRows.Close()

	tagNames := make(map[uuid.UUID]string)
	data.Tags = []exportTag{}
	for tagRows.Next() {
		var t exportTag
		if err := tagRows.Scan(&t.ID, &t.Name, &t.Colour); err != nil {
			return ExportData{}, fmt.Errorf("scanning tag: %w", err)
		}
		tagNames[t.ID] = t.Name
		data.Tags = append(data.Tags, t)
	}
	if err := tagRows.Err(); err != nil {
		return ExportData{}, fmt.Errorf("iterating tags: %w", err)
	}

	// Fetch wins with tags
	winRows, err := s.pool.Query(ctx,
		`SELECT w.id, w.title, w.description, w.occurred_on, w.category,
			j.title, j.company, w.saving_minor, w.saving_currency, w.saving_period
		FROM wins w
		LEFT JOIN jobs j ON j.id = w.job_id AND j.user_id = w.user_id
		WHERE w.user_id = $1 ORDER BY w.occurred_on DESC`, userID)
	if err != nil {
		return ExportData{}, fmt.Errorf("fetching wins for export: %w", err)
	}
	defer winRows.Close()

	type winEntry struct {
		id  uuid.UUID
		win exportWin
	}
	var winEntries []winEntry
	data.Wins = []exportWin{}
	for winRows.Next() {
		var (
			we         winEntry
			jobTitle   *string
			jobCompany *string
		)
		if err := winRows.Scan(&we.id, &we.win.Title, &we.win.Description, &we.win.OccurredOn, &we.win.Category,
			&jobTitle, &jobCompany, &we.win.SavingMinor, &we.win.SavingCurrency, &we.win.SavingPeriod); err != nil {
			return ExportData{}, fmt.Errorf("scanning win: %w", err)
		}
		if jobTitle != nil && jobCompany != nil {
			we.win.Role = &exportWinRole{Title: *jobTitle, Company: *jobCompany}
		}
		we.win.Tags = []string{}
		winEntries = append(winEntries, we)
	}
	if err := winRows.Err(); err != nil {
		return ExportData{}, fmt.Errorf("iterating wins: %w", err)
	}

	// Load win tags
	if len(winEntries) > 0 {
		winIDs := make([]uuid.UUID, len(winEntries))
		for i, we := range winEntries {
			winIDs[i] = we.id
		}
		wtRows, err := s.pool.Query(ctx,
			`SELECT wt.win_id, t.name FROM win_tags wt
			JOIN tags t ON t.id = wt.tag_id
			WHERE wt.win_id = ANY($1) AND t.user_id = $2
			ORDER BY t.name`, winIDs, userID)
		if err != nil {
			return ExportData{}, fmt.Errorf("fetching win tags for export: %w", err)
		}
		defer wtRows.Close()

		winTagMap := make(map[uuid.UUID][]string)
		for wtRows.Next() {
			var winID uuid.UUID
			var tagName string
			if err := wtRows.Scan(&winID, &tagName); err != nil {
				return ExportData{}, fmt.Errorf("scanning win tag: %w", err)
			}
			winTagMap[winID] = append(winTagMap[winID], tagName)
		}
		if err := wtRows.Err(); err != nil {
			return ExportData{}, fmt.Errorf("iterating win tags: %w", err)
		}

		for i, we := range winEntries {
			if tags, ok := winTagMap[we.id]; ok {
				winEntries[i].win.Tags = tags
			}
		}
	}

	for _, we := range winEntries {
		data.Wins = append(data.Wins, we.win)
	}

	// Fetch jobs
	jobRows, err := s.pool.Query(ctx,
		`SELECT company, title, start_date, end_date, employment_type, location, work_mode, responsibilities,
			review_reminders, review_months, review_next_date
		FROM jobs WHERE user_id = $1 ORDER BY start_date DESC`, userID)
	if err != nil {
		return ExportData{}, fmt.Errorf("fetching jobs for export: %w", err)
	}
	defer jobRows.Close()

	data.Jobs = []exportJob{}
	for jobRows.Next() {
		var (
			j      exportJob
			months []int16
		)
		if err := jobRows.Scan(&j.Company, &j.Title, &j.StartDate, &j.EndDate,
			&j.EmploymentType, &j.Location, &j.WorkMode, &j.Responsibilities,
			&j.ReviewReminders, &months, &j.ReviewNextDate); err != nil {
			return ExportData{}, fmt.Errorf("scanning job: %w", err)
		}
		j.ReviewMonths = make([]int, len(months))
		for i, m := range months {
			j.ReviewMonths[i] = int(m)
		}
		data.Jobs = append(data.Jobs, j)
	}
	if err := jobRows.Err(); err != nil {
		return ExportData{}, fmt.Errorf("iterating jobs: %w", err)
	}

	// Fetch certifications
	certRows, err := s.pool.Query(ctx,
		`SELECT name, provider, status, earned_date, expiry_date, credential_url
		FROM certifications WHERE user_id = $1 ORDER BY created_at DESC`, userID)
	if err != nil {
		return ExportData{}, fmt.Errorf("fetching certifications for export: %w", err)
	}
	defer certRows.Close()

	data.Certifications = []exportCert{}
	for certRows.Next() {
		var ce exportCert
		if err := certRows.Scan(&ce.Name, &ce.Provider, &ce.Status,
			&ce.EarnedDate, &ce.ExpiryDate, &ce.CredentialURL); err != nil {
			return ExportData{}, fmt.Errorf("scanning certification: %w", err)
		}
		data.Certifications = append(data.Certifications, ce)
	}
	if err := certRows.Err(); err != nil {
		return ExportData{}, fmt.Errorf("iterating certifications: %w", err)
	}

	// Fetch skills
	skillRows, err := s.pool.Query(ctx,
		`SELECT name, category, proficiency, notes
		FROM skills WHERE user_id = $1 ORDER BY name`, userID)
	if err != nil {
		return ExportData{}, fmt.Errorf("fetching skills for export: %w", err)
	}
	defer skillRows.Close()

	data.Skills = []exportSkill{}
	for skillRows.Next() {
		var sk exportSkill
		if err := skillRows.Scan(&sk.Name, &sk.Category, &sk.Proficiency, &sk.Notes); err != nil {
			return ExportData{}, fmt.Errorf("scanning skill: %w", err)
		}
		data.Skills = append(data.Skills, sk)
	}
	if err := skillRows.Err(); err != nil {
		return ExportData{}, fmt.Errorf("iterating skills: %w", err)
	}

	// Fetch compensation. This is decrypted here for the user's own JSON export
	// and is deliberately never written to the Markdown CV. When no encryptor is
	// configured the feature is disabled, so the slice stays empty.
	data.Compensation = []exportComp{}
	if s.encryptor != nil && !forMarkdown {
		compRows, err := s.pool.Query(ctx,
			`SELECT j.company, j.title, c.effective_date, c.currency, c.pay_basis, c.encrypted_data, c.nonce
			FROM compensation c
			JOIN jobs j ON j.id = c.job_id
			WHERE c.user_id = $1
			ORDER BY c.effective_date DESC`, userID)
		if err != nil {
			return ExportData{}, fmt.Errorf("fetching compensation for export: %w", err)
		}
		defer compRows.Close()

		for compRows.Next() {
			var (
				ce            exportComp
				encryptedData []byte
				nonce         []byte
			)
			if err := compRows.Scan(&ce.Company, &ce.Title, &ce.EffectiveDate,
				&ce.Currency, &ce.PayBasis, &encryptedData, &nonce); err != nil {
				return ExportData{}, fmt.Errorf("scanning compensation: %w", err)
			}
			plaintext, err := s.encryptor.Decrypt(encryptedData, nonce)
			if err != nil {
				return ExportData{}, fmt.Errorf("decrypting compensation: %w", err)
			}
			// The blob's keys (base, bonus, equity, other, note) line up with
			// exportComp's tags, so unmarshalling fills only the amount fields and
			// leaves the columns scanned above untouched.
			if err := json.Unmarshal(plaintext, &ce); err != nil {
				return ExportData{}, fmt.Errorf("unmarshalling compensation amounts: %w", err)
			}
			data.Compensation = append(data.Compensation, ce)
		}
		if err := compRows.Err(); err != nil {
			return ExportData{}, fmt.Errorf("iterating compensation: %w", err)
		}
	}

	var wp exportWeeklyPrompt
	err = s.pool.QueryRow(ctx,
		`SELECT enabled, weekday, slot, paused_at FROM weekly_prompt_preferences WHERE user_id = $1`, userID,
	).Scan(&wp.Enabled, &wp.Weekday, &wp.Slot, &wp.PausedAt)
	switch {
	case err == nil:
		data.WeeklyPrompt = &wp
	case !errors.Is(err, pgx.ErrNoRows):
		return ExportData{}, fmt.Errorf("fetching weekly prompt for export: %w", err)
	}

	if forMarkdown {
		data.ReviewPackets, err = s.markdownReviewPackets(ctx, userID)
	} else {
		data.ReviewPackets, err = s.exportReviewPackets(ctx, userID)
	}
	if err != nil {
		return ExportData{}, err
	}

	return data, nil
}

// markdownReviewPackets loads only the packet fields the Markdown export
// renders, leaving documents, items and share links unread.
func (s *Service) markdownReviewPackets(ctx context.Context, userID uuid.UUID) ([]exportPacket, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT title, period_start, period_end, template
		FROM review_packets WHERE user_id = $1
		ORDER BY updated_at DESC, id`, userID)
	if err != nil {
		return nil, fmt.Errorf("fetching review packets for markdown export: %w", err)
	}
	defer rows.Close()

	packets := []exportPacket{}
	for rows.Next() {
		var p exportPacket
		if err := rows.Scan(&p.Title, &p.PeriodStart, &p.PeriodEnd, &p.Template); err != nil {
			return nil, fmt.Errorf("scanning review packet for markdown export: %w", err)
		}
		packets = append(packets, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating review packets for markdown export: %w", err)
	}
	return packets, nil
}

// exportReviewPackets loads every review packet for the user with its items
// and share links, using one query per table and grouping the children in Go.
// The result is never nil.
func (s *Service) exportReviewPackets(ctx context.Context, userID uuid.UUID) ([]exportPacket, error) {
	packets := []exportPacket{}

	packetRows, err := s.pool.Query(ctx,
		`SELECT p.id, p.title, p.period_preset, p.period_start, p.period_end, p.template,
			COALESCE(
				(SELECT j.title || ', ' || j.company FROM jobs j
				WHERE j.id = p.role_job_id AND j.user_id = p.user_id),
				p.role_label),
			p.role_job_id IS NULL AND p.role_label IS NOT NULL,
			p.intro, p.goals, p.created_at, p.updated_at, p.document
		FROM review_packets p WHERE p.user_id = $1
		ORDER BY p.updated_at DESC, p.id`, userID)
	if err != nil {
		return nil, fmt.Errorf("fetching review packets for export: %w", err)
	}
	defer packetRows.Close()

	index := make(map[uuid.UUID]int)
	for packetRows.Next() {
		var (
			id       uuid.UUID
			p        exportPacket
			document []byte
		)
		if err := packetRows.Scan(&id, &p.Title, &p.PeriodPreset, &p.PeriodStart, &p.PeriodEnd,
			&p.Template, &p.RoleLabel, &p.RoleDeleted,
			&p.Intro, &p.Goals, &p.CreatedAt, &p.UpdatedAt, &document); err != nil {
			return nil, fmt.Errorf("scanning review packet: %w", err)
		}
		p.Document = json.RawMessage(document)
		p.Items = []exportPacketItem{}
		p.ShareLinks = []exportShareLink{}
		index[id] = len(packets)
		packets = append(packets, p)
	}
	if err := packetRows.Err(); err != nil {
		return nil, fmt.Errorf("iterating review packets: %w", err)
	}
	if len(packets) == 0 {
		return packets, nil
	}

	// Excluded items are exported too: their notes are part of the user's
	// curation and are stored nowhere else. Rows for a packet created or
	// deleted between these queries are skipped rather than treated as errors.
	itemRows, err := s.pool.Query(ctx,
		`SELECT packet_id, source_type, included, highlight_rank, note, content
		FROM review_packet_items WHERE user_id = $1
		ORDER BY source_type, highlight_rank NULLS LAST, id`, userID)
	if err != nil {
		return nil, fmt.Errorf("fetching review packet items for export: %w", err)
	}
	defer itemRows.Close()

	for itemRows.Next() {
		var (
			packetID uuid.UUID
			it       exportPacketItem
			content  []byte
		)
		if err := itemRows.Scan(&packetID, &it.SourceType, &it.Included, &it.HighlightRank,
			&it.Note, &content); err != nil {
			return nil, fmt.Errorf("scanning review packet item: %w", err)
		}
		i, ok := index[packetID]
		if !ok {
			continue
		}
		it.Content = json.RawMessage(content)
		packets[i].Items = append(packets[i].Items, it)
	}
	if err := itemRows.Err(); err != nil {
		return nil, fmt.Errorf("iterating review packet items: %w", err)
	}

	linkRows, err := s.pool.Query(ctx,
		`SELECT packet_id, label, created_at, expires_at, revoked_at,
			first_opened_at, last_opened_at, open_count
		FROM packet_share_links WHERE user_id = $1
		ORDER BY created_at DESC, id`, userID)
	if err != nil {
		return nil, fmt.Errorf("fetching packet share links for export: %w", err)
	}
	defer linkRows.Close()

	for linkRows.Next() {
		var (
			packetID uuid.UUID
			l        exportShareLink
		)
		if err := linkRows.Scan(&packetID, &l.Label, &l.CreatedAt, &l.ExpiresAt, &l.RevokedAt,
			&l.FirstOpenedAt, &l.LastOpenedAt, &l.OpenCount); err != nil {
			return nil, fmt.Errorf("scanning packet share link: %w", err)
		}
		i, ok := index[packetID]
		if !ok {
			continue
		}
		packets[i].ShareLinks = append(packets[i].ShareLinks, l)
	}
	if err := linkRows.Err(); err != nil {
		return nil, fmt.Errorf("iterating packet share links: %w", err)
	}

	return packets, nil
}

// ExportMarkdown fetches all user data and formats it as a Markdown document.
func (s *Service) ExportMarkdown(ctx context.Context, userID uuid.UUID) (string, error) {
	data, err := s.collect(ctx, userID, true)
	if err != nil {
		return "", err
	}

	var b strings.Builder

	b.WriteString("# Career Portfolio\n\n")
	b.WriteString(fmt.Sprintf("**Name:** %s\n", data.User.Name))
	b.WriteString(fmt.Sprintf("**Email:** %s\n", data.User.Email))
	if data.User.Timezone != nil {
		fmt.Fprintf(&b, "**Time zone:** %s\n", *data.User.Timezone)
	}
	if line := weeklyPromptLine(data.WeeklyPrompt); line != "" {
		fmt.Fprintf(&b, "**Weekly prompt:** %s\n", line)
	}
	b.WriteString(fmt.Sprintf("**Exported:** %s\n\n", data.ExportedAt.Format("2 January 2006")))

	// Jobs
	if len(data.Jobs) > 0 {
		b.WriteString("## Work Experience\n\n")
		for _, j := range data.Jobs {
			dateRange := j.StartDate.String()
			if j.EndDate != nil {
				dateRange += " to " + j.EndDate.String()
			} else {
				dateRange += " to Present"
			}
			b.WriteString(fmt.Sprintf("### %s at %s\n\n", j.Title, j.Company))
			b.WriteString(fmt.Sprintf("**Period:** %s\n", dateRange))
			b.WriteString(fmt.Sprintf("**Type:** %s\n", labelOr(employmentTypeLabels, j.EmploymentType)))
			if j.Location != nil && *j.Location != "" {
				b.WriteString(fmt.Sprintf("**Location:** %s\n", *j.Location))
			}
			if j.WorkMode != "" && j.WorkMode != "onsite" {
				b.WriteString(fmt.Sprintf("**Work mode:** %s\n", labelOr(workModeLabels, j.WorkMode)))
			}
			if line := reviewCycleLine(j); line != "" {
				fmt.Fprintf(&b, "**Review cycle:** %s\n", line)
			}
			if j.Responsibilities != nil && *j.Responsibilities != "" {
				b.WriteString(fmt.Sprintf("\n%s\n", *j.Responsibilities))
			}
			b.WriteString("\n")
		}
	}

	// Wins
	if len(data.Wins) > 0 {
		b.WriteString("## Achievements\n\n")
		for _, w := range data.Wins {
			b.WriteString(fmt.Sprintf("### %s\n\n", w.Title))
			b.WriteString(fmt.Sprintf("**Date:** %s\n", w.OccurredOn.String()))
			b.WriteString(fmt.Sprintf("**Category:** %s\n", w.Category))
			if w.Role != nil {
				fmt.Fprintf(&b, "**Role:** %s, %s\n", w.Role.Title, w.Role.Company)
			}
			if saved := formatSaving(w.SavingMinor, w.SavingCurrency, w.SavingPeriod); saved != "" {
				fmt.Fprintf(&b, "**Saved:** %s\n", saved)
			}
			if len(w.Tags) > 0 {
				b.WriteString(fmt.Sprintf("**Tags:** %s\n", strings.Join(w.Tags, ", ")))
			}
			if w.Description != nil && *w.Description != "" {
				b.WriteString(fmt.Sprintf("\n%s\n", *w.Description))
			}
			b.WriteString("\n")
		}
	}

	// Certifications
	if len(data.Certifications) > 0 {
		b.WriteString("## Certifications\n\n")
		for _, c := range data.Certifications {
			b.WriteString(fmt.Sprintf("### %s\n\n", c.Name))
			b.WriteString(fmt.Sprintf("**Provider:** %s\n", c.Provider))
			b.WriteString(fmt.Sprintf("**Status:** %s\n", c.Status))
			if c.EarnedDate != nil && !c.EarnedDate.IsZero() {
				b.WriteString(fmt.Sprintf("**Earned:** %s\n", c.EarnedDate.String()))
			}
			if c.ExpiryDate != nil && !c.ExpiryDate.IsZero() {
				b.WriteString(fmt.Sprintf("**Expires:** %s\n", c.ExpiryDate.String()))
			}
			if c.CredentialURL != nil && *c.CredentialURL != "" {
				b.WriteString(fmt.Sprintf("**Credential:** %s\n", *c.CredentialURL))
			}
			b.WriteString("\n")
		}
	}

	// Skills
	if len(data.Skills) > 0 {
		b.WriteString("## Skills\n\n")
		b.WriteString("| Skill | Category | Proficiency |\n")
		b.WriteString("|-------|----------|-------------|\n")
		for _, sk := range data.Skills {
			cat := ""
			if sk.Category != nil {
				cat = *sk.Category
			}
			b.WriteString(fmt.Sprintf("| %s | %s | %d/5 |\n", sk.Name, cat, sk.Proficiency))
		}
		b.WriteString("\n")
	}

	writeReviewPacketsMarkdown(&b, data.ReviewPackets)

	// Tags
	if len(data.Tags) > 0 {
		b.WriteString("## Tags\n\n")
		tagStrs := make([]string, len(data.Tags))
		for i, t := range data.Tags {
			tagStrs[i] = t.Name
		}
		b.WriteString(strings.Join(tagStrs, ", "))
		b.WriteString("\n")
	}

	return b.String(), nil
}

// writeReviewPacketsMarkdown lists each review packet by title, period and
// template only. The Markdown file is the artefact users commonly share, and a
// packet's intro and goals were written for a manager, so they stay in the
// JSON export.
func writeReviewPacketsMarkdown(b *strings.Builder, packets []exportPacket) {
	if len(packets) == 0 {
		return
	}
	b.WriteString("## Review Packets\n\n")
	for _, p := range packets {
		fmt.Fprintf(b, "### %s\n\n", p.Title)
		fmt.Fprintf(b, "**Period:** %s to %s\n", p.PeriodStart.String(), p.PeriodEnd.String())
		fmt.Fprintf(b, "**Template:** %s\n\n", p.Template)
	}
}

// currencySymbols covers the currencies most users record. Anything else is
// written as its ISO code, which is unambiguous if less friendly.
var currencySymbols = map[string]string{
	"GBP": "£",
	"EUR": "€",
	"USD": "$",
}

// formatSaving renders a saving for the Markdown export, for example
// "£12,000 a year" or "€1,250.50". Amounts are minor units with two decimal
// places, matching how the frontend enters them. It returns "" when there is
// no saving to show.
// Human labels for the stored enum values, matching the frontend's lib/jobs.ts.
var (
	employmentTypeLabels = map[string]string{
		"full_time":  "Full-time",
		"part_time":  "Part-time",
		"contract":   "Contract",
		"freelance":  "Freelance",
		"internship": "Internship",
		"education":  "Education",
		"volunteer":  "Volunteer",
	}
	workModeLabels = map[string]string{
		"onsite": "On-site",
		"hybrid": "Hybrid",
		"remote": "Remote",
	}
)

// labelOr falls back to the stored value so an unexpected one is still exported.
func labelOr(labels map[string]string, value string) string {
	if l, ok := labels[value]; ok {
		return l
	}
	return value
}

func formatSaving(minor *int64, currency, period *string) string {
	if minor == nil || *minor <= 0 {
		return ""
	}

	major := *minor / 100
	cents := *minor % 100
	amount := groupThousands(major)
	if cents != 0 {
		amount += fmt.Sprintf(".%02d", cents)
	}

	code := ""
	if currency != nil {
		code = *currency
	}
	if symbol, ok := currencySymbols[code]; ok {
		amount = symbol + amount
	} else if code != "" {
		amount = code + " " + amount
	}

	if period != nil && *period == "annual" {
		amount += " a year"
	}
	return amount
}

// groupThousands writes a non-negative integer with comma separators.
func groupThousands(n int64) string {
	digits := fmt.Sprintf("%d", n)
	var b strings.Builder
	for i, d := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(d)
	}
	return b.String()
}

var weekdayNames = map[int]string{
	1: "Mondays", 2: "Tuesdays", 3: "Wednesdays", 4: "Thursdays", 5: "Fridays", 6: "Saturdays", 7: "Sundays",
}

var slotTimes = map[string]string{"morning": "09:00", "afternoon": "15:00", "evening": "19:00"}

// weeklyPromptLine reads "Fridays at 15:00", "Fridays at 15:00 (paused)" or
// "Off"; empty when the user never set it.
func weeklyPromptLine(wp *exportWeeklyPrompt) string {
	if wp == nil {
		return ""
	}
	if !wp.Enabled {
		return "Off"
	}
	line := fmt.Sprintf("%s at %s", weekdayNames[wp.Weekday], slotTimes[wp.Slot])
	if wp.PausedAt != nil {
		line += " (paused)"
	}
	return line
}

// reviewCycleLine reads "January and July", with the next exact date and
// whether reminders are on; empty when no months are set.
func reviewCycleLine(j exportJob) string {
	if len(j.ReviewMonths) == 0 {
		return ""
	}
	names := make([]string, 0, len(j.ReviewMonths))
	for _, m := range j.ReviewMonths {
		if m >= 1 && m <= 12 {
			names = append(names, time.Month(m).String())
		}
	}
	line := joinAnd(names)
	if j.ReviewNextDate != nil {
		line += ", next on " + j.ReviewNextDate.Format("2 January 2006")
	}
	if j.ReviewReminders {
		line += ", reminders on"
	} else {
		line += ", reminders off"
	}
	return line
}

func joinAnd(items []string) string {
	switch len(items) {
	case 0:
		return ""
	case 1:
		return items[0]
	default:
		return strings.Join(items[:len(items)-1], ", ") + " and " + items[len(items)-1]
	}
}
