package search

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/trackmycareer/app/internal/middleware"
)

type fakeSearcher struct {
	err         error
	gotQ        string
	gotParams   ResultsParams
	gotDeadline map[string]time.Duration
}

func (f *fakeSearcher) noteDeadline(ctx context.Context, name string) {
	if f.gotDeadline == nil {
		f.gotDeadline = map[string]time.Duration{}
	}
	if d, ok := ctx.Deadline(); ok {
		f.gotDeadline[name] = time.Until(d)
	}
}

func (f *fakeSearcher) Palette(ctx context.Context, _ uuid.UUID, rawQ string) (PaletteResult, error) {
	f.noteDeadline(ctx, "palette")
	f.gotQ = rawQ
	if f.err != nil {
		return PaletteResult{}, f.err
	}
	return emptyPalette(), nil
}

func (f *fakeSearcher) Results(ctx context.Context, _ uuid.UUID, rp ResultsParams) (ResultsPage, error) {
	f.noteDeadline(ctx, "results")
	f.gotParams = rp
	if f.err != nil {
		return ResultsPage{}, f.err
	}
	return emptyResults(resultsRequest{}), nil
}

// newTestRouter mirrors the production wiring: the request logger runs first
// and the routes sit under /api/v1/search.
func newTestRouter(s searcher) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(middleware.RequestLogger())
	r.Use(func(c *gin.Context) {
		c.Set("user_id", testUser)
		c.Next()
	})
	h := &Handler{service: s}
	g := r.Group("/api/v1/search")
	g.GET("", h.Palette)
	g.GET("/results", h.Results)
	return r
}

func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return &buf
}

func TestHandlerStatuses(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		cancel     bool
		wantStatus int
		wantMsg    string
	}{
		{"success", nil, false, http.StatusOK, ""},
		{"validation", invalid("q must be at least 2 characters"), false, http.StatusBadRequest, "q must be at least 2 characters"},
		{"timeout", fmt.Errorf("palette search: %w", context.DeadlineExceeded), false, http.StatusServiceUnavailable, "search is unavailable, try again"},
		{"internal", errors.New("boom"), false, http.StatusInternalServerError, "an internal error occurred"},
		{"client went away", fmt.Errorf("x: %w", context.Canceled), true, statusClientClosed, ""},
		{"cancelled error but client still there", fmt.Errorf("x: %w", context.Canceled), false, http.StatusInternalServerError, "an internal error occurred"},
	}
	for _, path := range []string{"/api/v1/search?q=kube", "/api/v1/search/results?q=kube"} {
		for _, tt := range tests {
			t.Run(path+" "+tt.name, func(t *testing.T) {
				captureLogs(t)
				r := newTestRouter(&fakeSearcher{err: tt.err})
				req := httptest.NewRequest(http.MethodGet, path, nil)
				if tt.cancel {
					ctx, cancel := context.WithCancel(req.Context())
					cancel()
					req = req.WithContext(ctx)
				}
				w := httptest.NewRecorder()
				r.ServeHTTP(w, req)

				if w.Code != tt.wantStatus {
					t.Fatalf("status = %d, want %d", w.Code, tt.wantStatus)
				}
				if got := w.Header().Get("Cache-Control"); got != "no-store" {
					t.Fatalf("Cache-Control = %q", got)
				}
				if tt.wantMsg != "" {
					var body struct {
						Message string `json:"message"`
					}
					if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
						t.Fatal(err)
					}
					if body.Message != tt.wantMsg {
						t.Fatalf("message = %q, want %q", body.Message, tt.wantMsg)
					}
				}
			})
		}
	}
}

func TestHandlerPassesParameters(t *testing.T) {
	fs := &fakeSearcher{}
	r := newTestRouter(fs)
	q := url.Values{
		"q": {"kube"}, "type": {"win"}, "date_from": {"2026-01-01"}, "date_to": {"2026-02-01"},
		"category": {"general"}, "tag": {"t"}, "sort": {"newest"}, "limit": {"10"}, "offset": {"20"},
	}
	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/v1/search/results?"+q.Encode(), nil))
	want := ResultsParams{Q: "kube", Type: "win", DateFrom: "2026-01-01", DateTo: "2026-02-01",
		Category: "general", Tag: "t", Sort: "newest", Limit: "10", Offset: "20"}
	if fs.gotParams != want {
		t.Fatalf("params = %+v, want %+v", fs.gotParams, want)
	}
}

// Both handlers give the whole request one deadline, so a request that makes
// several database calls still reaches its 503 within requestTimeout.
func TestHandlerSetsRequestDeadline(t *testing.T) {
	tests := []struct {
		name, path string
	}{
		{"palette", "/api/v1/search?q=kube"},
		{"results", "/api/v1/search/results?q=kube"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			fs := &fakeSearcher{}
			newTestRouter(fs).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, tc.path, nil))
			got, ok := fs.gotDeadline[tc.name]
			if !ok {
				t.Fatal("service called without a deadline")
			}
			if got <= 0 || got > requestTimeout {
				t.Fatalf("deadline in %v, want within (0, %v]", got, requestTimeout)
			}
		})
	}
}

// Search terms must never be written to the logs, whatever the outcome. The
// request logger records the path without the query string, the handlers
// never log q, and repository errors that could quote the tsquery text are
// reduced to their SQLSTATE before anything logs them.
func TestSearchTermsNeverLogged(t *testing.T) {
	const term = "redundancyplanning"
	query := url.Values{"q": {term + " " + term + "s"}}.Encode()

	// A tsquery syntax error quotes the query text in its message.
	leakyPgErr := &pgconn.PgError{
		Severity: "ERROR", Code: "42601",
		Message: `syntax error in tsquery: "` + term + `"`,
		Detail:  term,
	}
	expired, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancel()

	outcomes := []struct {
		name string
		err  error
	}{
		{"success", nil},
		{"validation error", invalid("q must be at most 200 characters")},
		{"postgres error quoting the term", dbError(context.Background(), "running search batch", leakyPgErr)},
		{"client error quoting the term", dbError(context.Background(), "running search batch", errors.New("cannot encode "+term))},
		{"timeout", dbError(expired, "running search batch", leakyPgErr)},
		{"client went away", dbError(context.Background(), "running search batch", context.Canceled)},
	}

	for _, path := range []string{"/api/v1/search", "/api/v1/search/results"} {
		for _, o := range outcomes {
			t.Run(path+" "+o.name, func(t *testing.T) {
				buf := captureLogs(t)
				r := newTestRouter(&fakeSearcher{err: o.err})
				r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, path+"?"+query, nil))

				out := buf.String()
				if !strings.Contains(out, "path="+path+" ") {
					t.Fatalf("request was not logged with its bare path: %s", out)
				}
				for _, leak := range []string{term, "q=", "redundancy"} {
					if strings.Contains(out, leak) {
						t.Fatalf("log contains %q: %s", leak, out)
					}
				}
			})
		}
	}
}

func TestDBError(t *testing.T) {
	const term = "secretterm"
	expired, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancel()

	tests := []struct {
		name     string
		ctx      context.Context
		err      error
		wantIs   error
		wantText string
	}{
		{"postgres error keeps only the SQLSTATE", context.Background(),
			&pgconn.PgError{Code: "42601", Message: "syntax error in tsquery: " + term}, nil, "SQLSTATE 42601"},
		{"statement timeout is a timeout", context.Background(),
			&pgconn.PgError{Code: "57014", Message: "canceling statement due to statement timeout " + term}, context.DeadlineExceeded, "deadline exceeded"},
		{"wrapped postgres error", context.Background(),
			fmt.Errorf("batch: %w", &pgconn.PgError{Code: "22023", Message: term}), nil, "SQLSTATE 22023"},
		{"fired timeout", expired, errors.New("conn closed " + term), context.DeadlineExceeded, "deadline exceeded"},
		{"deadline error without a fired context", context.Background(), fmt.Errorf("x: %w", context.DeadlineExceeded), context.DeadlineExceeded, "deadline exceeded"},
		{"cancelled", context.Background(), fmt.Errorf("x: %w", context.Canceled), context.Canceled, "canceled"},
		{"other error keeps only its type", context.Background(), errors.New("encode " + term), nil, "*errors.errorString"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := dbError(tt.ctx, "op", tt.err)
			if strings.Contains(got.Error(), term) {
				t.Fatalf("error text leaks the term: %v", got)
			}
			if !strings.Contains(got.Error(), tt.wantText) {
				t.Fatalf("error %q does not contain %q", got, tt.wantText)
			}
			if tt.wantIs != nil && !errors.Is(got, tt.wantIs) {
				t.Fatalf("error %v is not %v", got, tt.wantIs)
			}
		})
	}
}

// gin.Recovery dumps the request line, query string included, when it
// recovers a panic in debug mode. Recover must catch the panic first.
func TestRecoverKeepsTermsOutOfPanicLogs(t *testing.T) {
	const term = "redundancyplanning"

	tests := []struct {
		name        string
		withRecover bool
		panicWith   any
		wantStatus  int
		wantLeak    bool
	}{
		{"gin alone leaks the query (the reason Recover exists)", false, "boom", http.StatusInternalServerError, true},
		{"Recover keeps the query out", true, "boom", http.StatusInternalServerError, false},
		{"Recover with an error value", true, errors.New("index out of range"), http.StatusInternalServerError, false},
		{"Recover with an aborted handler", true, http.ErrAbortHandler, http.StatusOK, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logs := captureLogs(t)
			var ginOut bytes.Buffer
			prevWriter, prevMode := gin.DefaultErrorWriter, gin.Mode()
			gin.DefaultErrorWriter = &ginOut
			gin.SetMode(gin.DebugMode)
			t.Cleanup(func() {
				gin.DefaultErrorWriter = prevWriter
				gin.SetMode(prevMode)
			})

			r := gin.New()
			r.Use(middleware.RequestLogger(), gin.Recovery())
			g := r.Group("/api/v1/search")
			if tt.withRecover {
				g.Use(Recover())
			}
			g.GET("", func(*gin.Context) { panic(tt.panicWith) })

			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/search?q="+term, nil))

			if w.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", w.Code, tt.wantStatus)
			}
			all := logs.String() + ginOut.String()
			if leaked := strings.Contains(all, term); leaked != tt.wantLeak {
				t.Fatalf("leaked = %v, want %v:\n%s", leaked, tt.wantLeak, all)
			}
			if tt.withRecover && tt.panicWith != http.ErrAbortHandler && !strings.Contains(logs.String(), "panic recovered") {
				t.Fatalf("panic was not logged: %s", logs.String())
			}
		})
	}
}
