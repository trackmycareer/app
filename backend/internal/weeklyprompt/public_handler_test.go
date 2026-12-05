package weeklyprompt

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/trackmycareer/app/internal/emailtoken"
)

func publicRouter(h *harness) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	ph := NewPublicHandler(h.svc)
	g := r.Group("/api/v1/email-actions", PublicHeaders())
	g.GET("/:token", ph.Status)
	g.POST("/:token", ph.Act)
	g.GET("/:token/unsubscribe", ph.RedirectToPage)
	g.POST("/:token/unsubscribe", ph.OneClick)
	return r
}

func do(r *gin.Engine, method, path, contentType, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestPublicEndpoints(t *testing.T) {
	const form = "application/x-www-form-urlencoded"
	tests := []struct {
		name        string
		method      string
		suffix      string
		contentType string
		body        string
		badToken    bool
		wantStatus  int
		wantEnabled bool
		wantBody    string
	}{
		{name: "status is read only", method: http.MethodGet, wantStatus: http.StatusOK, wantEnabled: true, wantBody: `"purpose":"weekly_prompt"`},
		{name: "turn off", method: http.MethodPost, contentType: "application/json", body: `{"action":"turn_off"}`, wantStatus: http.StatusOK},
		{name: "unknown action", method: http.MethodPost, contentType: "application/json", body: `{"action":"delete"}`, wantStatus: http.StatusBadRequest, wantEnabled: true},
		{name: "malformed json", method: http.MethodPost, contentType: "application/json", body: `{`, wantStatus: http.StatusBadRequest, wantEnabled: true},
		{name: "oversized body", method: http.MethodPost, contentType: "application/json", body: `{"action":"turn_off","x":"` + strings.Repeat("a", 5000) + `"}`, wantStatus: http.StatusBadRequest, wantEnabled: true},
		{name: "browser GET on one-click URL redirects", method: http.MethodGet, suffix: "/unsubscribe", wantStatus: http.StatusSeeOther, wantEnabled: true},
		{name: "one-click POST", method: http.MethodPost, suffix: "/unsubscribe", contentType: form, body: "List-Unsubscribe=One-Click", wantStatus: http.StatusOK, wantBody: "You will no longer receive the weekly prompt."},
		{name: "one-click without the form field", method: http.MethodPost, suffix: "/unsubscribe", contentType: form, body: "", wantStatus: http.StatusBadRequest, wantEnabled: true},
		{name: "one-click wrong value", method: http.MethodPost, suffix: "/unsubscribe", contentType: form, body: "List-Unsubscribe=Yes", wantStatus: http.StatusBadRequest, wantEnabled: true},
		{name: "one-click as json", method: http.MethodPost, suffix: "/unsubscribe", contentType: "application/json", body: `{"List-Unsubscribe":"One-Click"}`, wantStatus: http.StatusBadRequest, wantEnabled: true},
		{name: "unknown token status", method: http.MethodGet, badToken: true, wantStatus: http.StatusNotFound, wantEnabled: true, wantBody: invalidLinkMessage},
		{name: "unknown token action", method: http.MethodPost, badToken: true, contentType: "application/json", body: `{"action":"turn_off"}`, wantStatus: http.StatusNotFound, wantEnabled: true, wantBody: invalidLinkMessage},
		{name: "unknown token one-click", method: http.MethodPost, suffix: "/unsubscribe", badToken: true, contentType: form, body: "List-Unsubscribe=One-Click", wantStatus: http.StatusNotFound, wantEnabled: true, wantBody: invalidLinkMessage},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t, true)
			h.turnOn(5, SlotAfternoon)
			token := h.tokens.issue(h.userID, emailtoken.PurposeWeeklyPrompt, h.now.Add(time.Hour))
			if tt.badToken {
				token, _, _ = emailtoken.Generate()
			}
			w := do(publicRouter(h), tt.method, "/api/v1/email-actions/"+token+tt.suffix, tt.contentType, tt.body)

			if w.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d: %s", w.Code, tt.wantStatus, w.Body.String())
			}
			if h.prefs().Enabled != tt.wantEnabled {
				t.Errorf("enabled = %v, want %v", h.prefs().Enabled, tt.wantEnabled)
			}
			if tt.wantBody != "" && !strings.Contains(w.Body.String(), tt.wantBody) {
				t.Errorf("body %s missing %q", w.Body.String(), tt.wantBody)
			}
			if w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Referrer-Policy") != "no-referrer" {
				t.Errorf("missing privacy headers: %v", w.Header())
			}
			if bytes.Contains(w.Body.Bytes(), []byte("sam@example.com")) {
				t.Error("a token response must never reveal the email address")
			}
			if tt.wantStatus == http.StatusSeeOther {
				if loc := w.Header().Get("Location"); loc != "https://app.example/unsubscribe/"+token {
					t.Errorf("Location = %q", loc)
				}
			}
		})
	}
}

// Every unusable token gives the same 404 body, so responses cannot be used
// to tell an expired token from one that never existed.
func TestPublicInvalidTokensLookAlike(t *testing.T) {
	h := newHarness(t, true)
	r := publicRouter(h)
	expired := h.tokens.issue(h.userID, emailtoken.PurposeWeeklyPrompt, h.now.Add(-time.Minute))
	other := h.tokens.issue(h.userID, "calendar_feed", h.now.Add(time.Hour))
	unknown, _, _ := emailtoken.Generate()

	var bodies []string
	for _, tok := range []string{"short", expired, other, unknown} {
		w := do(r, http.MethodGet, "/api/v1/email-actions/"+tok, "", "")
		if w.Code != http.StatusNotFound {
			t.Fatalf("token %q: status %d", tok, w.Code)
		}
		bodies = append(bodies, w.Body.String())
	}
	for _, b := range bodies[1:] {
		if b != bodies[0] {
			t.Errorf("bodies differ: %q vs %q", b, bodies[0])
		}
	}
}
