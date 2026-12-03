// Command seed-testuser creates one verified test user on a running local API
// and fills it with a large, realistic career history for volume and UI
// testing.
//
// All data is created through the HTTP API so validation, compensation
// encryption, tag linking and gamification run exactly as they do in the app.
// The database is touched once, to mark the new user's email as verified,
// because the verified route group needs that claim in the JWT.
//
// Usage (from app/backend, with the API already running):
//
//	go run ./cmd/seed-testuser -scale large
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"math"
	"math/rand"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
)

const dateLayout = "2006-01-02"

type scaleSpec struct {
	mainJobs, sideJobs int
	intern             bool
	wins, certs        int
	skills, apps       int
	packets            int
}

var scales = map[string]scaleSpec{
	"small":  {mainJobs: 6, sideJobs: 1, wins: 300, certs: 40, skills: 80, apps: 100, packets: 3},
	"medium": {mainJobs: 7, sideJobs: 2, wins: 1000, certs: 55, skills: 110, apps: 180, packets: 4},
	"large":  {mainJobs: 7, sideJobs: 2, intern: true, wins: 2500, certs: 65, skills: 130, apps: 240, packets: 6},
	"huge":   {mainJobs: 8, sideJobs: 2, intern: true, wins: 6000, certs: 80, skills: 150, apps: 300, packets: 8},
}

type options struct {
	api, dbURL, email, password, name, scale string
	years, workers                           int
	seed                                     int64
	force                                    bool
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "seed-testuser:", err)
		os.Exit(1)
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func run() error {
	now := time.Now().UTC()
	var o options
	flag.StringVar(&o.api, "api", envOr("SEED_API_URL", "http://localhost:8080/api/v1"), "API base URL including /api/v1 (env SEED_API_URL)")
	flag.StringVar(&o.dbURL, "database-url", os.Getenv("DATABASE_URL"), "Postgres URL, used only to mark the user verified (env DATABASE_URL)")
	flag.StringVar(&o.email, "email", fmt.Sprintf("seed+%d@example.test", now.Unix()), "email for the new user")
	flag.StringVar(&o.password, "password", envOr("SEED_PASSWORD", "SeedTestUser!2026"), "password for the new user (env SEED_PASSWORD)")
	flag.StringVar(&o.name, "name", "Sam Whitfield", "display name for the new user")
	flag.IntVar(&o.years, "years", 20, "length of the career history in years (3 to 45)")
	flag.StringVar(&o.scale, "scale", "large", "data volume: small, medium, large or huge")
	flag.Int64Var(&o.seed, "seed", 1, "random seed; the same seed gives the same content relative to today")
	flag.IntVar(&o.workers, "workers", 8, "concurrent API requests (1 to 16)")
	flag.BoolVar(&o.force, "force", false, "allow an API host that is not local")
	flag.Parse()

	sc, ok := scales[o.scale]
	if !ok {
		return fmt.Errorf("unknown -scale %q (use small, medium, large or huge)", o.scale)
	}
	if o.years < 3 || o.years > 45 {
		return errors.New("-years must be between 3 and 45")
	}
	if o.workers < 1 || o.workers > 16 {
		return errors.New("-workers must be between 1 and 16")
	}
	if len(o.password) < 8 {
		return errors.New("-password must be at least 8 characters")
	}
	if o.dbURL == "" {
		return errors.New("DATABASE_URL (or -database-url) is required to mark the user verified")
	}
	if err := checkSafety(o); err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	start := time.Now()
	c := newAPIClient(o.api)

	fmt.Printf("Seeding %s at scale %q over %d years (seed %d)\n", o.email, o.scale, o.years, o.seed)
	userID, err := createVerifiedUser(ctx, c, o)
	if err != nil {
		return err
	}

	s := &seeder{
		c:       c,
		r:       rand.New(rand.NewSource(o.seed)),
		today:   time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC),
		workers: o.workers,
		sc:      sc,
		years:   o.years,
		userTag: now.Unix(),
	}
	if err := s.seedAll(ctx, o); err != nil {
		return err
	}

	s.printSummary(o, userID, time.Since(start))
	return nil
}

// checkSafety refuses production and, unless -force, any API host that is not
// local. Single label hosts are allowed because they are Docker Compose
// service names (for example "api").
func checkSafety(o options) error {
	if strings.EqualFold(os.Getenv("ENV"), "production") {
		return errors.New("refusing to run with ENV=production")
	}
	u, err := url.Parse(o.api)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return fmt.Errorf("invalid -api URL %q", o.api)
	}
	if o.force {
		fmt.Println("warning: -force given, skipping the local host check")
		return nil
	}
	host := strings.ToLower(u.Hostname())
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || host == "host.docker.internal" {
		return nil
	}
	if ip := net.ParseIP(host); ip != nil {
		if ip.IsLoopback() {
			return nil
		}
		return fmt.Errorf("API host %s is not loopback; pass -force if you really mean it", host)
	}
	if !strings.Contains(host, ".") {
		return nil
	}
	return fmt.Errorf("API host %s does not look local; pass -force if you really mean it", host)
}

type tokenResp struct {
	AccessToken string `json:"access_token"`
	MFARequired bool   `json:"mfa_required"`
}

// createVerifiedUser registers, marks the email verified in the database, then
// logs in again so the new access token carries email_verified=true. That is
// one register call and one login call against the IP rate limiters.
func createVerifiedUser(ctx context.Context, c *apiClient, o options) (string, error) {
	var reg tokenResp
	resp, err := c.doRaw(ctx, http.MethodPost, "/auth/register", map[string]any{
		"email": o.email, "password": o.password, "name": o.name, "accept_terms": true,
	}, &reg, false)
	if err != nil {
		if isStatus(err, http.StatusForbidden) {
			return "", fmt.Errorf("registration is disabled on this instance; enable it in the admin settings: %w", err)
		}
		return "", fmt.Errorf("registering: %w", err)
	}
	c.setTokens(reg.AccessToken, refreshCookie(resp))

	var me struct {
		ID    string `json:"id"`
		Email string `json:"email"`
	}
	if err := c.do(ctx, http.MethodGet, "/user/me", nil, &me); err != nil {
		return "", fmt.Errorf("fetching new user: %w", err)
	}
	if me.ID == "" {
		return "", errors.New("GET /user/me returned no id")
	}

	if err := markVerified(ctx, o.dbURL, me.ID, me.Email); err != nil {
		return "", err
	}

	var login tokenResp
	resp, err = c.doRaw(ctx, http.MethodPost, "/auth/login", map[string]any{
		"email": o.email, "password": o.password,
	}, &login, false)
	if err != nil {
		return "", fmt.Errorf("logging in after verification: %w", err)
	}
	if login.MFARequired {
		return "", errors.New("login asked for MFA, which a brand new user should not have")
	}
	if login.AccessToken == "" {
		return "", errors.New("login returned no access token")
	}
	c.setTokens(login.AccessToken, refreshCookie(resp))
	fmt.Println("User registered, verified and logged in")
	return me.ID, nil
}

// markVerified is the only database write. Connection errors are reported
// without detail because pgx includes host and user in them.
func markVerified(ctx context.Context, dbURL, userID, email string) error {
	dbCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	conn, err := pgx.Connect(dbCtx, dbURL)
	if err != nil {
		return errors.New("could not connect to the database; check DATABASE_URL is reachable from this machine")
	}
	defer func() { _ = conn.Close(context.Background()) }()

	tag, err := conn.Exec(dbCtx,
		`UPDATE users SET email_verified = TRUE, email_verified_at = NOW() WHERE id = $1 AND email = $2`,
		userID, email)
	if err != nil {
		return fmt.Errorf("marking user verified: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return fmt.Errorf("marking user verified: expected 1 row, updated %d (is DATABASE_URL the same database the API uses?)", tag.RowsAffected())
	}
	return nil
}

/* --------------------------------- seeder --------------------------------- */

type seeder struct {
	c       *apiClient
	r       *rand.Rand
	today   time.Time
	workers int
	sc      scaleSpec
	years   int
	userTag int64

	tagIDs  []string
	jobs    []jobPlan
	jobIDs  []string
	winIDs  []string
	certIDs []string
	skillID []string

	counts       map[string]int
	compSkipped  bool
	linkStates   map[string]int
	warnings     []string
	username     string
	profileReady bool
}

type idResp struct {
	ID string `json:"id"`
}

func (s *seeder) seedAll(ctx context.Context, o options) error {
	s.counts = map[string]int{}
	s.linkStates = map[string]int{}

	steps := []struct {
		name string
		fn   func(context.Context) error
	}{
		{"tags", s.seedTags},
		{"jobs", s.seedJobs},
		{"compensation", s.seedCompensation},
		{"wins", s.seedWins},
		{"certifications", s.seedCerts},
		{"skills", s.seedSkills},
		{"skill evidence", s.seedEvidence},
		{"applications", s.seedApplications},
	}
	for _, st := range steps {
		fmt.Printf("Seeding %s\n", st.name)
		if err := st.fn(ctx); err != nil {
			return fmt.Errorf("seeding %s: %w", st.name, err)
		}
	}

	// The remaining steps are non-essential; a failure is reported, not fatal.
	optional := []struct {
		name string
		fn   func(context.Context, options) error
	}{
		{"profile settings", s.seedProfile},
		{"notification preferences", s.seedNotificationPrefs},
		{"review packets", s.seedPackets},
	}
	for _, st := range optional {
		fmt.Printf("Seeding %s\n", st.name)
		if err := st.fn(ctx, o); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			s.warnings = append(s.warnings, fmt.Sprintf("%s: %v", st.name, err))
		}
	}
	return nil
}

/* ---------------------------------- helpers -------------------------------- */

func (s *seeder) pick(list []string) string { return list[s.r.Intn(len(list))] }

func (s *seeder) chance(p float64) bool { return s.r.Float64() < p }

func (s *seeder) between(lo, hi int) int { return lo + s.r.Intn(hi-lo+1) }

func (s *seeder) weighted(weights []int) int {
	total := 0
	for _, w := range weights {
		total += w
	}
	n := s.r.Intn(total)
	for i, w := range weights {
		if n < w {
			return i
		}
		n -= w
	}
	return len(weights) - 1
}

// fill replaces each {placeholder} with a random filler, one at a time and in
// a fixed order so output is deterministic.
func (s *seeder) fill(tmpl string) string {
	for _, key := range fillerOrder {
		for strings.Contains(tmpl, key) {
			tmpl = strings.Replace(tmpl, key, s.pick(fillers[key]), 1)
		}
	}
	return tmpl
}

func ptr[T any](v T) *T { return &v }

func fmtDate(t time.Time) string { return t.Format(dateLayout) }

func datePtr(t time.Time) *string { return ptr(fmtDate(t)) }

func addDays(t time.Time, d int) time.Time { return t.AddDate(0, 0, d) }

func daysBetween(a, b time.Time) int { return int(b.Sub(a).Hours() / 24) }

func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

func maxTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

/* ----------------------------------- tags ---------------------------------- */

func (s *seeder) seedTags(ctx context.Context) error {
	s.tagIDs = make([]string, len(tagDefs))
	err := runPool(ctx, "tags", s.workers, len(tagDefs), func(ctx context.Context, i int) error {
		var out idResp
		if err := s.c.do(ctx, http.MethodPost, "/tags", map[string]string{"name": tagDefs[i].name, "colour": tagDefs[i].colour}, &out); err != nil {
			return err
		}
		s.tagIDs[i] = out.ID
		return nil
	})
	s.counts["tags"] = len(tagDefs)
	return err
}

/* ----------------------------------- jobs ---------------------------------- */

type jobReq struct {
	Company          string  `json:"company"`
	Title            string  `json:"title"`
	StartDate        string  `json:"start_date"`
	EndDate          *string `json:"end_date,omitempty"`
	EmploymentType   string  `json:"employment_type"`
	TransitionType   *string `json:"transition_type,omitempty"`
	Location         *string `json:"location,omitempty"`
	WorkMode         string  `json:"work_mode"`
	Responsibilities *string `json:"responsibilities,omitempty"`
	Notes            *string `json:"notes,omitempty"`
	SortOrder        int     `json:"sort_order"`
}

type jobPlan struct {
	req     jobReq
	kind    string // main, education, internship, contract, part_time, freelance, volunteer
	level   int
	company companyDef
	start   time.Time
	end     time.Time // today for the current job
	current bool
}

func (s *seeder) responsibilities() *string {
	if s.chance(0.1) {
		return nil
	}
	n := s.between(3, 6)
	lines := make([]string, 0, n)
	for _, i := range s.r.Perm(len(responsibilityLines))[:n] {
		lines = append(lines, "- "+s.fill(responsibilityLines[i]))
	}
	return ptr(strings.Join(lines, "\n"))
}

func (s *seeder) workMode(c companyDef, start time.Time) string {
	if c.remote {
		return "remote"
	}
	if start.Before(s.today.AddDate(-6, 0, 0)) {
		if s.chance(0.8) {
			return "onsite"
		}
		return "hybrid"
	}
	switch p := s.r.Float64(); {
	case p < 0.6:
		return "hybrid"
	case p < 0.85:
		return "remote"
	default:
		return "onsite"
	}
}

// planCareer lays out the main track as consecutive roles from graduate to
// head of engineering, then adds education, an optional internship and a few
// overlapping side roles. Only the last main role is current.
func (s *seeder) planCareer() []jobPlan {
	careerStart := s.today.AddDate(-s.years, 0, 0)
	n := s.sc.mainJobs
	weights := make([]float64, n)
	sum := 0.0
	for i := range weights {
		weights[i] = 0.6 + s.r.Float64()
		sum += weights[i]
	}
	totalDays := float64(daysBetween(careerStart, s.today))

	var plans []jobPlan
	used := map[string]bool{}
	cursor := careerStart
	var prev *jobPlan
	for i := 0; i < n; i++ {
		dur := int(totalDays * weights[i] / sum)
		transition := "first_role"
		var comp companyDef
		level := int(math.Round(float64(i) * float64(len(careerLadder)-1) / float64(n-1)))
		title := careerLadder[level]
		start := cursor
		if i > 0 {
			switch p := s.r.Float64(); {
			case p < 0.28:
				transition = "promotion"
				comp = prev.company
			case p < 0.38:
				transition = "lateral_move"
				comp = prev.company
				level = prev.level
				title = careerLadder[level] + s.pick(lateralSuffixes)
			default:
				transition = "company_change"
				gap := s.between(0, 30)
				start = addDays(cursor, gap)
				dur -= gap
			}
		}
		if comp.name == "" {
			for {
				comp = companies[s.r.Intn(len(companies))]
				if !used[comp.name] {
					break
				}
			}
		}
		used[comp.name] = true

		end := addDays(start, dur)
		current := i == n-1
		if current {
			end = s.today
		}
		mode := s.workMode(comp, start)
		loc := comp.location
		if mode == "remote" {
			loc = "Remote, UK"
		}
		p := jobPlan{
			kind: "main", level: level, company: comp, start: start, end: end, current: current,
			req: jobReq{
				Company: comp.name, Title: title, StartDate: fmtDate(start),
				EmploymentType: "full_time", TransitionType: ptr(transition),
				Location: ptr(loc), WorkMode: mode, Responsibilities: s.responsibilities(),
			},
		}
		if !current {
			p.req.EndDate = datePtr(end)
		}
		if s.chance(0.5) {
			p.req.Notes = ptr(s.fill(s.pick(jobNotes)))
		}
		plans = append(plans, p)
		prev = &plans[len(plans)-1]
		cursor = addDays(end, 1)
	}

	edu := jobPlan{
		kind: "education", level: -1, start: careerStart.AddDate(-3, 0, -30), end: addDays(careerStart, -40),
		req: jobReq{
			Company: "University of Manchester", Title: "BSc (Hons) Computer Science",
			EmploymentType: "education", Location: ptr("Manchester"), WorkMode: "onsite",
			Notes: ptr("First class honours. Final year project on distributed consensus."),
		},
	}
	extras := []jobPlan{edu}
	if s.sc.intern {
		st := careerStart.AddDate(-1, -3, 0)
		extras = append(extras, jobPlan{
			kind: "internship", level: 0, company: companyDef{name: "Arm", currency: "GBP"},
			start: st, end: st.AddDate(0, 3, 0),
			req: jobReq{
				Company: "Arm", Title: "Software Engineering Intern", EmploymentType: "internship",
				Location: ptr("Cambridge"), WorkMode: "onsite", Responsibilities: s.responsibilities(),
			},
		})
	}

	sides := []jobPlan{
		{kind: "contract", req: jobReq{Company: "Fenwick Digital (via Hays)", Title: "Contract Backend Developer", EmploymentType: "contract", Location: ptr("Remote, UK"), WorkMode: "remote"}},
		{kind: "part_time", req: jobReq{Company: "Leeds Beckett University", Title: "Visiting Lecturer, Software Engineering", EmploymentType: "part_time", Location: ptr("Leeds"), WorkMode: "onsite"}},
		{kind: "freelance", req: jobReq{Company: "Self-employed", Title: "Freelance Web Developer", EmploymentType: "freelance", Location: ptr("Remote, UK"), WorkMode: "remote"}},
		{kind: "volunteer", req: jobReq{Company: "Code Club", Title: "Volunteer Club Leader", EmploymentType: "volunteer", Location: ptr("Sheffield"), WorkMode: "onsite"}},
	}
	for i := 0; i < s.sc.sideJobs && i < len(sides); i++ {
		sp := sides[i]
		anchor := plans[1+s.r.Intn(n-2)]
		span := daysBetween(anchor.start, anchor.end)
		sp.start = addDays(anchor.start, s.r.Intn(maxInt(1, span-120)))
		sp.end = minTime(addDays(sp.start, s.between(60, 270)), addDays(s.today, -30))
		sp.level = -1
		sp.company = companyDef{name: sp.req.Company, currency: "GBP"}
		sp.req.Responsibilities = s.responsibilities()
		extras = append(extras, sp)
	}
	for i := range extras {
		extras[i].req.StartDate = fmtDate(extras[i].start)
		extras[i].req.EndDate = datePtr(extras[i].end)
	}

	plans = append(plans, extras...)
	sort.SliceStable(plans, func(a, b int) bool { return plans[a].start.Before(plans[b].start) })
	for i := range plans {
		plans[i].req.SortOrder = i
	}
	return plans
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func (s *seeder) seedJobs(ctx context.Context) error {
	s.jobs = s.planCareer()
	s.jobIDs = make([]string, len(s.jobs))
	// Sequential so creation order matches the timeline.
	for i, p := range s.jobs {
		var out idResp
		if err := s.c.do(ctx, http.MethodPost, "/jobs", p.req, &out); err != nil {
			return err
		}
		s.jobIDs[i] = out.ID
	}
	s.counts["jobs"] = len(s.jobs)
	return nil
}

/* ------------------------------- compensation ------------------------------ */

type amounts struct {
	Base   int64   `json:"base"`
	Bonus  int64   `json:"bonus"`
	Equity int64   `json:"equity"`
	Other  int64   `json:"other"`
	Note   *string `json:"note,omitempty"`
}

type compReq struct {
	JobID         string  `json:"job_id"`
	EffectiveDate string  `json:"effective_date"`
	Currency      string  `json:"currency"`
	PayBasis      string  `json:"pay_basis"`
	Amounts       amounts `json:"amounts"`
}

var fx = map[string]float64{"GBP": 1, "USD": 1.27, "EUR": 1.17}

// minor converts whole units to minor units (pennies or cents), rounded to
// the given whole-unit step.
func minor(v float64, step float64) int64 {
	return int64(math.Round(v/step)*step) * 100
}

func (s *seeder) planCompensation() []compReq {
	var out []compReq
	for i, p := range s.jobs {
		jobID := s.jobIDs[i]
		switch p.kind {
		case "main", "internship":
			yearsAgo := s.today.Sub(p.start).Hours() / 24 / 365
			base := float64(ladderSalary[p.level]) * math.Pow(0.975, yearsAgo) * (0.95 + s.r.Float64()*0.13)
			if p.kind == "internship" {
				base = 20000 * math.Pow(0.975, yearsAgo)
			}
			cur := p.company.currency
			base *= fx[cur]
			basis := "annual"
			div := 1.0
			if cur == "EUR" {
				basis, div = "monthly", 12
			}
			note := "Starting package"
			if p.req.TransitionType != nil && *p.req.TransitionType == "promotion" {
				note = "Promotion to " + p.req.Title
			}
			first := amounts{Base: minor(base/div, 100), Note: ptr(note)}
			if p.company.equity {
				first.Equity = minor(base*(0.1+s.r.Float64()*0.15), 500)
			}
			out = append(out, compReq{JobID: jobID, EffectiveDate: fmtDate(p.start), Currency: cur, PayBasis: basis, Amounts: first})

			for d := p.start.AddDate(1, 0, s.between(-20, 40)); d.Before(p.end); d = d.AddDate(1, 0, 0) {
				base *= 1 + 0.02 + s.r.Float64()*0.05
				a := amounts{Base: minor(base/div, 100)}
				if s.chance(0.4) {
					a.Note = ptr(s.pick([]string{"Annual pay review", "Cost of living rise", "Market adjustment after benchmarking", "Pay review, rated strong"}))
				}
				if p.company.equity && s.chance(0.5) {
					a.Equity = minor(base*(0.05+s.r.Float64()*0.1), 500)
				}
				if s.chance(0.2) {
					a.Other = minor(1500+s.r.Float64()*3000, 50)
					if a.Note == nil {
						a.Note = ptr("Includes on call allowance")
					}
				}
				out = append(out, compReq{JobID: jobID, EffectiveDate: fmtDate(d), Currency: cur, PayBasis: basis, Amounts: a})

				if p.company.bonus && s.chance(0.7) {
					bd := addDays(d, s.between(30, 90))
					if bd.Before(p.end) {
						out = append(out, compReq{JobID: jobID, EffectiveDate: fmtDate(bd), Currency: cur, PayBasis: "one_off",
							Amounts: amounts{Bonus: minor(base*(0.05+s.r.Float64()*0.1), 50), Note: ptr("Annual bonus")}})
					}
				}
			}
		case "contract":
			rate := 450 + float64(s.r.Intn(250))
			out = append(out, compReq{JobID: jobID, EffectiveDate: fmtDate(p.start), Currency: "GBP", PayBasis: "daily",
				Amounts: amounts{Base: minor(rate, 25), Note: ptr("Outside IR35")}})
			if mid := addDays(p.start, 120); mid.Before(p.end) {
				out = append(out, compReq{JobID: jobID, EffectiveDate: fmtDate(mid), Currency: "GBP", PayBasis: "daily",
					Amounts: amounts{Base: minor(rate*1.08, 25), Note: ptr("Rate rise on extension")}})
			}
		case "part_time":
			out = append(out, compReq{JobID: jobID, EffectiveDate: fmtDate(p.start), Currency: "GBP", PayBasis: "hourly",
				Amounts: amounts{Base: minor(45+float64(s.r.Intn(25)), 1)}})
		case "freelance":
			out = append(out, compReq{JobID: jobID, EffectiveDate: fmtDate(p.start), Currency: "GBP", PayBasis: "weekly",
				Amounts: amounts{Base: minor(1800+float64(s.r.Intn(800)), 50), Note: ptr("Typical week, invoiced monthly")}})
		}
	}
	return out
}

func (s *seeder) seedCompensation(ctx context.Context) error {
	entries := s.planCompensation()
	if len(entries) == 0 {
		return nil
	}
	// Probe with the first entry: the routes only exist when the API has a
	// compensation encryption key configured.
	if err := s.c.do(ctx, http.MethodPost, "/compensation", entries[0], nil); err != nil {
		if isStatus(err, http.StatusNotFound) {
			s.compSkipped = true
			s.warnings = append(s.warnings, "compensation: routes not registered (no encryption key configured on the API), skipped")
			return nil
		}
		return err
	}
	rest := entries[1:]
	err := runPool(ctx, "compensation", s.workers, len(rest), func(ctx context.Context, i int) error {
		return s.c.do(ctx, http.MethodPost, "/compensation", rest[i], nil)
	})
	s.counts["compensation"] = len(entries)
	return err
}

/* ----------------------------------- wins ---------------------------------- */

type winReq struct {
	Title       string   `json:"title"`
	Description *string  `json:"description,omitempty"`
	OccurredOn  string   `json:"occurred_on"`
	Category    string   `json:"category"`
	TagIDs      []string `json:"tag_ids"`
}

func (s *seeder) sentences(n int) string {
	parts := make([]string, n)
	for i := range parts {
		parts[i] = s.pick(descriptionSentences)
	}
	return strings.Join(parts, " ")
}

func (s *seeder) winDescription(title string) *string {
	switch p := s.r.Float64(); {
	case p < 0.15:
		return nil
	case p < 0.45:
		return ptr(s.pick(descriptionSentences))
	case p < 0.8:
		return ptr(s.sentences(s.between(2, 4)))
	case p < 0.95:
		paras := make([]string, s.between(3, 5))
		for i := range paras {
			paras[i] = s.sentences(s.between(3, 5))
		}
		return ptr(strings.Join(paras, "\n\n"))
	default:
		var b strings.Builder
		b.WriteString("Context: " + title + ".\n\nWhat I did:\n")
		for i := 0; i < s.between(8, 20); i++ {
			b.WriteString("- " + s.fill(s.pick(responsibilityLines)) + "\n")
		}
		b.WriteString("\nOutcome:\n" + s.sentences(s.between(6, 12)))
		out := b.String()
		if len(out) > 9500 {
			out = out[:strings.LastIndex(out[:9500], " ")]
		}
		return ptr(out)
	}
}

// winDate skews towards recent years (people log more once they have the
// habit) and mostly avoids weekends.
func (s *seeder) winDate(first time.Time) time.Time {
	span := daysBetween(first, s.today)
	d := addDays(first, int(float64(span)*math.Pow(s.r.Float64(), 0.6)))
	if wd := d.Weekday(); (wd == time.Saturday || wd == time.Sunday) && s.chance(0.85) {
		if wd == time.Saturday {
			d = addDays(d, -1)
		} else {
			d = addDays(d, 1)
		}
	}
	if d.After(s.today) {
		d = s.today
	}
	return d
}

func (s *seeder) tagSubset(max int) []string {
	n := s.r.Intn(max + 1)
	out := make([]string, 0, n)
	for _, i := range s.r.Perm(len(s.tagIDs))[:n] {
		out = append(out, s.tagIDs[i])
	}
	return out
}

func (s *seeder) seedWins(ctx context.Context) error {
	first := s.today.AddDate(-s.years, 0, 14)
	reqs := make([]winReq, s.sc.wins)
	for i := range reqs {
		cat := winCategories[s.weighted(winCategoryWeights)]
		// Guarantee every category appears at least once.
		if i < len(winCategories) {
			cat = winCategories[i]
		}
		title := s.fill(s.pick(winTitles[cat]))
		reqs[i] = winReq{
			Title: title, Description: s.winDescription(title), OccurredOn: fmtDate(s.winDate(first)),
			Category: cat, TagIDs: s.tagSubset(4),
		}
	}
	s.winIDs = make([]string, len(reqs))
	err := runPool(ctx, "wins", s.workers, len(reqs), func(ctx context.Context, i int) error {
		var out idResp
		if err := s.c.do(ctx, http.MethodPost, "/wins", reqs[i], &out); err != nil {
			return err
		}
		s.winIDs[i] = out.ID
		return nil
	})
	s.counts["wins"] = len(reqs)
	return err
}

/* ------------------------------ certifications ----------------------------- */

type certReq struct {
	Name          string   `json:"name"`
	Provider      string   `json:"provider"`
	Status        string   `json:"status"`
	EarnedDate    *string  `json:"earned_date,omitempty"`
	ExpiryDate    *string  `json:"expiry_date,omitempty"`
	Cost          *float64 `json:"cost,omitempty"`
	Currency      string   `json:"currency"`
	CredentialURL *string  `json:"credential_url,omitempty"`
	StudyNotes    *string  `json:"study_notes,omitempty"`
	StudyProgress int      `json:"study_progress"`
}

func (s *seeder) credentialURL() *string {
	const hex = "0123456789abcdef"
	b := make([]byte, 32)
	for i := range b {
		b[i] = hex[s.r.Intn(16)]
	}
	h := string(b)
	return ptr(fmt.Sprintf("https://www.credly.com/badges/%s-%s-%s-%s-%s", h[:8], h[8:12], h[12:16], h[16:20], h[20:]))
}

// certKinds builds the status mix. The reminder scheduler only scans
// status=passed certs with an expiry date, so the 7, 30 and 90 day bands are
// passed certs; the expired status ones are separate.
func certKinds(n int) []string {
	kinds := []string{
		"due7", "due7", "due30", "due30", "due90", "due90", "overdue",
		"planning", "studying", "scheduled", "expired", "passed", "passed_noexpiry",
	}
	mix := []string{
		"passed", "passed", "passed", "passed_noexpiry", "passed_noexpiry",
		"expired", "expired", "planning", "studying", "studying", "scheduled",
	}
	for i := 0; len(kinds) < n; i++ {
		kinds = append(kinds, mix[i%len(mix)])
	}
	return kinds[:n]
}

func (s *seeder) seedCerts(ctx context.Context) error {
	kinds := certKinds(s.sc.certs)
	careerStart := s.today.AddDate(-s.years, 0, 0)
	careerDays := daysBetween(careerStart, s.today)
	order := s.r.Perm(len(certDefs))
	reqs := make([]certReq, len(kinds))
	for i, kind := range kinds {
		def := certDefs[order[i%len(order)]]
		name := def.name
		if i >= len(certDefs) {
			name += " (recertification)"
		}
		c := certReq{Name: name, Provider: def.provider, Currency: "GBP"}
		switch p := s.r.Float64(); {
		case p < 0.15:
		case p < 0.7:
			c.Cost = ptr(float64(s.between(60, 900)))
		case p < 0.95:
			c.Cost = ptr(float64(s.between(100, 400)) + 0.99)
			c.Currency = "USD"
		default:
			c.Cost = ptr(float64(s.between(150, 600)))
			c.Currency = "EUR"
		}

		earnedRandom := addDays(careerStart, s.r.Intn(careerDays))
		switch kind {
		case "due7", "due30", "due90", "overdue":
			days := map[string][2]int{"due7": {1, 6}, "due30": {9, 28}, "due90": {35, 85}, "overdue": {-6, -2}}[kind]
			exp := addDays(s.today, s.between(days[0], days[1]))
			c.Status, c.ExpiryDate, c.EarnedDate = "passed", datePtr(exp), datePtr(exp.AddDate(-3, 0, 0))
			c.StudyProgress = 100
			c.CredentialURL = s.credentialURL()
		case "passed":
			earned := maxTime(earnedRandom, s.today.AddDate(-2, -6, 0))
			c.Status, c.EarnedDate, c.ExpiryDate = "passed", datePtr(earned), datePtr(earned.AddDate(3, 0, 0))
			c.StudyProgress = 100
			if s.chance(0.8) {
				c.CredentialURL = s.credentialURL()
			}
		case "passed_noexpiry":
			c.Status, c.EarnedDate, c.StudyProgress = "passed", datePtr(earnedRandom), 100
			if s.chance(0.5) {
				c.CredentialURL = s.credentialURL()
			}
		case "expired":
			earned := minTime(earnedRandom, s.today.AddDate(-4, 0, 0))
			c.Status, c.EarnedDate, c.ExpiryDate = "expired", datePtr(earned), datePtr(earned.AddDate(s.between(2, 3), 0, 0))
			c.StudyProgress = 100
			if s.chance(0.6) {
				c.CredentialURL = s.credentialURL()
			}
		case "planning":
			c.Status, c.StudyProgress = "planning", s.between(0, 10)
		case "studying":
			c.Status, c.StudyProgress = "studying", s.between(15, 85)
		case "scheduled":
			c.Status, c.StudyProgress = "scheduled", s.between(80, 100)
			c.StudyNotes = ptr(fmt.Sprintf("Exam booked for %s. %s", addDays(s.today, s.between(5, 60)).Format("2 January 2006"), s.pick(studyNotes)))
		}
		if c.StudyNotes == nil && (c.Status != "passed" || s.chance(0.2)) {
			c.StudyNotes = ptr(s.pick(studyNotes))
		}
		reqs[i] = c
	}

	s.certIDs = make([]string, len(reqs))
	err := runPool(ctx, "certifications", s.workers, len(reqs), func(ctx context.Context, i int) error {
		var out idResp
		if err := s.c.do(ctx, http.MethodPost, "/certifications", reqs[i], &out); err != nil {
			return err
		}
		s.certIDs[i] = out.ID
		return nil
	})
	s.counts["certifications"] = len(reqs)
	return err
}

/* ---------------------------------- skills --------------------------------- */

type skillReq struct {
	Name        string  `json:"name"`
	Category    *string `json:"category,omitempty"`
	Proficiency int     `json:"proficiency"`
	Notes       *string `json:"notes,omitempty"`
}

func (s *seeder) seedSkills(ctx context.Context) error {
	defs := parseSkillDefs()
	n := s.sc.skills
	if n > len(defs) {
		n = len(defs)
	}
	reqs := make([]skillReq, n)
	for i, idx := range s.r.Perm(len(defs))[:n] {
		reqs[i] = skillReq{Name: defs[idx][0], Proficiency: 1 + s.weighted([]int{15, 30, 35, 20})}
		if s.chance(0.95) {
			reqs[i].Category = ptr(defs[idx][1])
		}
		if s.chance(0.3) {
			reqs[i].Notes = ptr(s.pick(skillNotes))
		}
	}
	s.skillID = make([]string, n)
	err := runPool(ctx, "skills", s.workers, n, func(ctx context.Context, i int) error {
		var out idResp
		if err := s.c.do(ctx, http.MethodPost, "/skills", reqs[i], &out); err != nil {
			return err
		}
		s.skillID[i] = out.ID
		return nil
	})
	s.counts["skills"] = n
	return err
}

type evidenceReq struct {
	skillID      string
	EvidenceType string `json:"evidence_type"`
	EvidenceID   string `json:"evidence_id"`
}

func (s *seeder) seedEvidence(ctx context.Context) error {
	var reqs []evidenceReq
	pools := map[string][]string{"win": s.winIDs, "job": s.jobIDs, "certification": s.certIDs}
	for i, sk := range s.skillID {
		k := s.weighted([]int{10, 20, 25, 20, 15, 10})
		if i == 0 {
			k = 3
		}
		seen := map[string]bool{}
		for j := 0; j < k; j++ {
			typ := []string{"win", "job", "certification"}[s.weighted([]int{60, 25, 15})]
			if i == 0 {
				typ = []string{"win", "job", "certification"}[j]
			}
			id := s.pick(pools[typ])
			if seen[id] {
				continue
			}
			seen[id] = true
			reqs = append(reqs, evidenceReq{skillID: sk, EvidenceType: typ, EvidenceID: id})
		}
	}
	err := runPool(ctx, "skill evidence", s.workers, len(reqs), func(ctx context.Context, i int) error {
		return s.c.do(ctx, http.MethodPost, "/skills/"+reqs[i].skillID+"/evidence", reqs[i], nil)
	})
	s.counts["skill evidence"] = len(reqs)
	return err
}

/* ------------------------------- applications ------------------------------ */

type appReq struct {
	Company     string  `json:"company"`
	Title       string  `json:"title"`
	Status      string  `json:"status"`
	Location    *string `json:"location,omitempty"`
	WorkMode    *string `json:"work_mode,omitempty"`
	JobURL      *string `json:"job_url,omitempty"`
	Source      *string `json:"source,omitempty"`
	Salary      *string `json:"salary,omitempty"`
	AppliedDate *string `json:"applied_date,omitempty"`
	Notes       *string `json:"notes,omitempty"`
	SortOrder   int     `json:"sort_order"`
}

var appStatuses = []string{"wishlist", "applied", "screen", "interview", "offer", "accepted", "rejected"}

func (s *seeder) salaryText() *string {
	k := 80 + s.r.Intn(80)
	opts := []string{
		fmt.Sprintf("£%d,000 to £%d,000", k, k+15),
		fmt.Sprintf("Up to £%dk plus equity", k+20),
		fmt.Sprintf("£%d to £%d a day, outside IR35", 550+s.r.Intn(100), 700+s.r.Intn(150)),
		fmt.Sprintf("$%d,000 to $%d,000", k+60, k+90),
		fmt.Sprintf("€%d,000", k+10),
		"Competitive",
		"Not disclosed",
	}
	if s.chance(0.1) {
		return nil
	}
	return ptr(s.pick(opts))
}

func (s *seeder) seedApplications(ctx context.Context) error {
	orderByStatus := map[string]int{}
	reqs := make([]appReq, s.sc.apps)
	for i := range reqs {
		st := appStatuses[s.weighted([]int{15, 30, 12, 10, 4, 2, 27})]
		if i < len(appStatuses) {
			st = appStatuses[i]
		}
		orderByStatus[st] += 1 + s.r.Intn(3)
		company := s.pick(applicationCompanies)
		a := appReq{
			Company: company, Title: s.pick(applicationTitles), Status: st,
			Location: ptr(s.pick(applicationLocations)), Source: ptr(s.pick(applicationSources)),
			Salary: s.salaryText(), SortOrder: orderByStatus[st],
		}
		if s.chance(0.9) {
			a.WorkMode = ptr([]string{"onsite", "hybrid", "remote"}[s.weighted([]int{15, 50, 35})])
		}
		if s.chance(0.7) {
			slug := strings.Map(func(r rune) rune {
				if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
					return r
				}
				return '-'
			}, strings.ToLower(company))
			a.JobURL = ptr(fmt.Sprintf("https://jobs.example.com/%s/%d", slug, 10000+s.r.Intn(90000)))
		}
		if st != "wishlist" {
			back := s.between(1, 540)
			if st == "rejected" || st == "accepted" {
				back = s.between(30, 540)
			}
			a.AppliedDate = datePtr(addDays(s.today, -back))
		}
		if note := s.pick(applicationNotes); note != "" {
			a.Notes = ptr(note)
		}
		reqs[i] = a
	}
	err := runPool(ctx, "applications", s.workers, len(reqs), func(ctx context.Context, i int) error {
		return s.c.do(ctx, http.MethodPost, "/applications", reqs[i], nil)
	})
	s.counts["applications"] = len(reqs)
	return err
}

/* ------------------------- profile and notifications ----------------------- */

func (s *seeder) seedProfile(ctx context.Context, o options) error {
	s.username = fmt.Sprintf("seed-%d", s.userTag)
	current := s.jobs[0]
	for _, j := range s.jobs {
		if j.current {
			current = j
		}
	}
	body := map[string]any{
		"name":         o.name,
		"username":     s.username,
		"bio":          fmt.Sprintf("Engineer with %d years across fintech, media and public sector teams in the UK. I care about reliable systems, clear writing and growing the people around me. Currently %s at %s.", s.years, current.req.Title, current.req.Company),
		"location":     "Leeds, UK",
		"headline":     current.req.Title + " at " + current.req.Company,
		"open_to_work": "open",
		"profile_visibility": map[string]bool{
			"jobs": true, "certifications": true, "skills": true, "wins": true,
		},
	}
	if err := s.c.do(ctx, http.MethodPut, "/user/me/profile", body, nil); err != nil {
		return err
	}
	s.profileReady = true
	return nil
}

// seedNotificationPrefs turns every reminder band on, in app only, so the
// expiring certifications produce visible reminders without sending email to
// an example.test address.
func (s *seeder) seedNotificationPrefs(ctx context.Context, _ options) error {
	return s.c.do(ctx, http.MethodPut, "/notifications/preferences", map[string]bool{
		"enabled": true, "remind_90": true, "remind_30": true, "remind_7": true,
		"channel_email": false, "channel_in_app": true,
	}, nil)
}

/* ------------------------------- review packets ---------------------------- */

type packetSource struct {
	Wins []struct {
		ID string `json:"id"`
	} `json:"wins"`
	Certifications []struct {
		ID string `json:"id"`
	} `json:"certifications"`
	Skills []struct {
		ID string `json:"id"`
	} `json:"skills"`
}

type packetItem struct {
	SourceType    string  `json:"source_type"`
	SourceID      string  `json:"source_id"`
	Included      bool    `json:"included"`
	HighlightRank *int    `json:"highlight_rank"`
	Note          *string `json:"note"`
}

type packetWrite struct {
	Title          string       `json:"title"`
	PeriodPreset   string       `json:"period_preset"`
	PeriodStart    string       `json:"period_start"`
	PeriodEnd      string       `json:"period_end"`
	Template       string       `json:"template"`
	TagSectionIDs  []string     `json:"tag_section_ids"`
	Intro          string       `json:"intro"`
	Goals          string       `json:"goals"`
	RefreshContent bool         `json:"refresh_content"`
	Items          []packetItem `json:"items"`
}

func (s *seeder) packetPeriod(preset string) (time.Time, time.Time) {
	switch preset {
	case "last_quarter":
		qStart := time.Date(s.today.Year(), time.Month((int(s.today.Month())-1)/3*3+1), 1, 0, 0, 0, 0, time.UTC)
		return qStart.AddDate(0, -3, 0), addDays(qStart, -1)
	case "last_6_months":
		return s.today.AddDate(0, -6, 0), s.today
	case "current_job":
		start := s.today
		for _, j := range s.jobs {
			if j.current {
				start = j.start
			}
		}
		return maxTime(start, s.today.AddDate(-2, 0, 1)), s.today
	default:
		end := s.today.AddDate(-1-s.r.Intn(3), -s.r.Intn(6), 0)
		return end.AddDate(0, -4, 0), end
	}
}

var packetNotes = []string{
	"First project I led end to end.",
	"Worth discussing in the promotion conversation.",
	"This took far longer than planned; the lessons are in the retro doc.",
	"Joint effort with the Platform team.",
}

func (s *seeder) seedPackets(ctx context.Context, _ options) error {
	templates := []string{"brag_doc", "by_tag", "chronological"}
	presets := []string{"last_quarter", "last_6_months", "current_job", "custom"}
	titles := map[string]string{
		"last_quarter": "Quarterly check in", "last_6_months": "Half year self review",
		"current_job": "Promotion case", "custom": "Retrospective",
	}
	created := 0
	for i := 0; i < s.sc.packets; i++ {
		tmpl, preset := templates[i%len(templates)], presets[i%len(presets)]
		from, to := s.packetPeriod(preset)

		var src packetSource
		q := url.Values{"from": {fmtDate(from)}, "to": {fmtDate(to)}}
		if err := s.c.do(ctx, http.MethodGet, "/packets/source?"+q.Encode(), nil, &src); err != nil {
			return fmt.Errorf("packet %d source: %w", i+1, err)
		}

		w := packetWrite{
			Title:        fmt.Sprintf("%s, %s to %s", titles[preset], from.Format("Jan 2006"), to.Format("Jan 2006")),
			PeriodPreset: preset, PeriodStart: fmtDate(from), PeriodEnd: fmtDate(to), Template: tmpl,
			TagSectionIDs: []string{}, Intro: s.pick(winIntros), Goals: s.pick(packetGoals),
		}
		if tmpl == "by_tag" {
			for _, k := range s.r.Perm(len(s.tagIDs))[:s.between(3, 5)] {
				w.TagSectionIDs = append(w.TagSectionIDs, s.tagIDs[k])
			}
		}
		rank := 1
		for k, win := range src.Wins {
			if k >= 1500 {
				break
			}
			it := packetItem{SourceType: "win", SourceID: win.ID, Included: s.chance(0.85)}
			if it.Included && rank <= 5 && s.chance(0.3) {
				it.HighlightRank = ptr(rank)
				rank++
			}
			if it.Included && s.chance(0.15) {
				it.Note = ptr(s.pick(packetNotes))
			}
			w.Items = append(w.Items, it)
		}
		for _, c := range src.Certifications {
			w.Items = append(w.Items, packetItem{SourceType: "certification", SourceID: c.ID, Included: s.chance(0.7)})
		}
		for _, sk := range src.Skills {
			w.Items = append(w.Items, packetItem{SourceType: "skill", SourceID: sk.ID, Included: true})
		}

		var pkt idResp
		if err := s.c.do(ctx, http.MethodPost, "/packets", w, &pkt); err != nil {
			return fmt.Errorf("packet %d: %w", i+1, err)
		}
		created++
		if err := s.seedLinks(ctx, i, pkt.ID); err != nil {
			return fmt.Errorf("packet %d links: %w", i+1, err)
		}
	}
	s.counts["review packets"] = created
	return nil
}

// seedLinks reaches every link state the API allows: active, extended (made
// for 7 days, then pushed to 90) and revoked. "Expired" needs time to pass,
// as the shortest expiry is 7 days.
func (s *seeder) seedLinks(ctx context.Context, i int, packetID string) error {
	type created struct {
		Link idResp `json:"link"`
	}
	mk := func(label string, days int) (string, error) {
		var out created
		err := s.c.do(ctx, http.MethodPost, "/packets/"+packetID+"/links", map[string]any{"label": label, "expires_in_days": days}, &out)
		return out.Link.ID, err
	}
	extend := func(linkID string) error {
		return s.c.do(ctx, http.MethodPatch, "/packets/"+packetID+"/links/"+linkID, map[string]int{"expires_in_days": 90}, nil)
	}
	revoke := func(linkID string) error {
		return s.c.do(ctx, http.MethodPost, "/packets/"+packetID+"/links/"+linkID+"/revoke", nil, nil)
	}

	plan := [][]string{
		{"active", "extended"},
		{"active", "revoked"},
		{"extended", "revoked", "active"},
		{},
	}[i%4]
	labels := []string{"Priya, line manager", "Promotion panel", "Tom, skip level", "Mentor"}
	for k, state := range plan {
		label := labels[k%len(labels)]
		days := []int{7, 30, 90}[s.r.Intn(3)]
		if state == "extended" {
			days = 7
		}
		id, err := mk(label, days)
		if err != nil {
			return err
		}
		switch state {
		case "extended":
			err = extend(id)
		case "revoked":
			err = revoke(id)
		}
		if err != nil {
			return err
		}
		s.linkStates[state]++
	}
	return nil
}

/* ---------------------------------- summary -------------------------------- */

func (s *seeder) printSummary(o options, userID string, took time.Duration) {
	fmt.Println()
	fmt.Println("Seed complete")
	order := []string{"tags", "jobs", "compensation", "wins", "certifications", "skills", "skill evidence", "applications", "review packets"}
	for _, k := range order {
		if k == "compensation" && s.compSkipped {
			fmt.Printf("  %-16s skipped\n", k)
			continue
		}
		fmt.Printf("  %-16s %d\n", k, s.counts[k])
	}
	fmt.Printf("  %-16s active %d, extended %d, revoked %d\n", "share links", s.linkStates["active"], s.linkStates["extended"], s.linkStates["revoked"])
	fmt.Printf("  %-16s %d\n", "awards", s.c.awards.Load())
	fmt.Printf("  %-16s %d (%d retried)\n", "API requests", s.c.requests.Load(), s.c.retries.Load())
	fmt.Printf("  %-16s %s\n", "took", took.Round(time.Second))
	for _, w := range s.warnings {
		fmt.Println("  warning:", w)
	}
	fmt.Println()
	fmt.Println("Log in with")
	fmt.Println("  email:   ", o.email)
	fmt.Println("  password:", o.password)
	fmt.Println("  user id: ", userID)
	if s.profileReady {
		fmt.Printf("  public profile: /u/%s\n", s.username)
	}
}
