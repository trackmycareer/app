package packet

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"golang.org/x/time/rate"

	"github.com/trackmycareer/app/internal/auth"
	"github.com/trackmycareer/app/internal/middleware"
)

const customDomain = "https://alex.example.com"

// stubTokens accepts "owner" and "reader" bearer tokens and rejects the rest.
type stubTokens struct{ owner, reader uuid.UUID }

func (s stubTokens) ValidateToken(tok string) (*auth.Claims, error) {
	switch tok {
	case "owner":
		return &auth.Claims{UserID: s.owner}, nil
	case "reader":
		return &auth.Claims{UserID: s.reader}, nil
	case "pending-owner":
		return &auth.Claims{UserID: s.owner, TokenType: "mfa_pending"}, nil
	}
	return nil, errors.New("invalid token")
}

func viewerRouter(f *fixture, limiter gin.HandlerFunc) *gin.Engine {
	gin.SetMode(gin.TestMode)
	h := NewHandler(f.svc, stubTokens{owner: f.owner, reader: f.other}, "http://localhost:5173, "+testFrontendURL+"/", testFrontendURL)
	r := gin.New()
	g := r.Group("/api/v1/shared")
	if limiter != nil {
		g.Use(ViewerHeaders(), limiter)
	} else {
		g.Use(ViewerHeaders())
	}
	g.GET("/:token", h.View)
	g.POST("/:token/opened", h.Opened)
	return r
}

func assertViewerHeaders(t *testing.T, w *httptest.ResponseRecorder) {
	t.Helper()
	want := map[string]string{
		"Cache-Control":   "no-store",
		"X-Robots-Tag":    "noindex, nofollow",
		"Referrer-Policy": "no-referrer",
	}
	for k, v := range want {
		if got := w.Header().Get(k); got != v {
			t.Errorf("%s = %q, want %q", k, got, v)
		}
	}
}

func TestViewerHandlerFailuresAreIdentical(t *testing.T) {
	var bodies []string
	for _, tc := range viewerCases() {
		if tc.name == "empty token" {
			continue // no route matches /shared/ without a token
		}
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			token := tc.token(t, f)
			router := viewerRouter(f, nil)

			req := httptest.NewRequest(http.MethodGet, "/api/v1/shared/"+url.PathEscape(token), nil)
			if !tc.originAllowed {
				req.Header.Set("Origin", customDomain)
			} else {
				req.Header.Set("Origin", testFrontendURL)
			}
			// A broken bearer token must never turn into a 401.
			req.Header.Set("Authorization", "Bearer garbage")
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)

			assertViewerHeaders(t, w)
			if tc.wantOK {
				if w.Code != http.StatusOK {
					t.Fatalf("status = %d, body %s", w.Code, w.Body)
				}
				return
			}
			if w.Code != http.StatusNotFound {
				t.Fatalf("status = %d, want 404", w.Code)
			}
			bodies = append(bodies, w.Body.String())
		})
	}
	for _, b := range bodies {
		if b != `{"message":"not found"}` {
			t.Fatalf("404 bodies differ: %q", b)
		}
	}
}

func TestOpenedHandler(t *testing.T) {
	tests := []struct {
		name      string
		auth      string
		origin    string
		badToken  bool
		wantCount int
	}{
		{"anonymous", "", "", false, 1},
		{"signed in reader", "Bearer reader", testFrontendURL, false, 1},
		{"owner", "Bearer owner", testFrontendURL, false, 0},
		{"owner lowercase scheme", "bearer owner", testFrontendURL, false, 0},
		{"mfa pending owner token is anonymous", "Bearer pending-owner", "", false, 1},
		{"expired bearer is anonymous", "Bearer expired", "", false, 1},
		{"custom domain", "", customDomain, false, 0},
		{"unknown token", "", "", true, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			created := f.create(t)
			out, err := f.svc.CreateLink(context.Background(), f.owner, created.ID, "Sam", 7)
			if err != nil {
				t.Fatal(err)
			}
			token := tokenFromURL(t, out.URL)
			if tc.badToken {
				token = "not-a-real-token"
			}
			req := httptest.NewRequest(http.MethodPost, "/api/v1/shared/"+token+"/opened", nil)
			if tc.auth != "" {
				req.Header.Set("Authorization", tc.auth)
			}
			if tc.origin != "" {
				req.Header.Set("Origin", tc.origin)
			}
			w := httptest.NewRecorder()
			viewerRouter(f, nil).ServeHTTP(w, req)

			if w.Code != http.StatusNoContent {
				t.Fatalf("status = %d, want 204", w.Code)
			}
			assertViewerHeaders(t, w)
			if got := f.repo.links[out.Link.ID].OpenCount; got != tc.wantCount {
				t.Fatalf("open_count = %d, want %d", got, tc.wantCount)
			}
		})
	}
}

func TestViewerRateLimitKeepsHeaders(t *testing.T) {
	f := newFixture(t)
	router := viewerRouter(f, middleware.IPRateLimit(rate.Limit(0), 1))
	codes := []int{}
	for i := 0; i < 2; i++ {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/shared/abc", nil))
		codes = append(codes, w.Code)
		assertViewerHeaders(t, w)
	}
	if codes[1] != http.StatusTooManyRequests {
		t.Fatalf("codes = %v, want second request limited", codes)
	}
}
