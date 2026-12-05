package middleware

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// Share link tokens are bearer secrets in the path. Whatever shape the request
// takes, the request log must never contain one.
func TestRequestLoggerRedactsShareTokens(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const token = "c2VjcmV0LXNoYXJlLXRva2VuLXZhbHVlLWZvci10ZXN0aW5n"

	tests := []struct {
		name     string
		method   string
		path     string
		wantPath string
	}{
		{"viewer route", http.MethodGet, "/api/v1/shared/" + token, "/api/v1/shared/:token"},
		{"opened route", http.MethodPost, "/api/v1/shared/" + token + "/opened", "/api/v1/shared/:token/opened"},
		{"unmatched nested path", http.MethodGet, "/api/v1/shared/" + token + "/extra/" + token, "/api/v1/shared/:redacted"},
		// gin answers the trailing slash redirect before any middleware runs, so
		// nothing is logged at all.
		{"trailing slash", http.MethodGet, "/api/v1/shared/" + token + "/", ""},
		{"unknown method", http.MethodDelete, "/api/v1/shared/" + token, "/api/v1/shared/:redacted"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			prev := slog.Default()
			slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
			t.Cleanup(func() { slog.SetDefault(prev) })

			r := gin.New()
			r.Use(RequestLogger())
			r.GET("/api/v1/shared/:token", func(c *gin.Context) { c.Status(http.StatusNotFound) })
			r.POST("/api/v1/shared/:token/opened", func(c *gin.Context) { c.Status(http.StatusNoContent) })

			req := httptest.NewRequest(tt.method, tt.path, nil)
			r.ServeHTTP(httptest.NewRecorder(), req)

			out := buf.String()
			if strings.Contains(out, token) {
				t.Fatalf("log contains the share token: %s", out)
			}
			if tt.wantPath == "" {
				return
			}
			if !strings.Contains(out, "path="+tt.wantPath) {
				t.Fatalf("log path: want %q in %s", tt.wantPath, out)
			}
		})
	}
}

func TestRequestLoggerKeepsOtherPaths(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })

	r := gin.New()
	r.Use(RequestLogger())
	r.GET("/api/v1/packets/:id", func(c *gin.Context) { c.Status(http.StatusOK) })
	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/v1/packets/abc", nil))

	if !strings.Contains(buf.String(), "path=/api/v1/packets/abc") {
		t.Fatalf("expected raw path for non shared routes, got %s", buf.String())
	}
}

// Email action tokens get the same treatment as share tokens, including the
// one-click unsubscribe POST that mail providers send.
func TestRequestLoggerRedactsEmailActionTokens(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const token = "AbCdEfGhIjKlMnOpQrStUvWxYz0123456789-_AbCdE"

	tests := []struct {
		name     string
		method   string
		path     string
		wantPath string
	}{
		{"status", http.MethodGet, "/api/v1/email-actions/" + token, "/api/v1/email-actions/:token"},
		{"action", http.MethodPost, "/api/v1/email-actions/" + token, "/api/v1/email-actions/:token"},
		{"one-click", http.MethodPost, "/api/v1/email-actions/" + token + "/unsubscribe", "/api/v1/email-actions/:token/unsubscribe"},
		{"unmatched", http.MethodGet, "/api/v1/email-actions/" + token + "/nope", "/api/v1/email-actions/:redacted"},
		{"unknown method", http.MethodPut, "/api/v1/email-actions/" + token, "/api/v1/email-actions/:redacted"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			prev := slog.Default()
			slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
			t.Cleanup(func() { slog.SetDefault(prev) })

			r := gin.New()
			r.Use(RequestLogger())
			ok := func(c *gin.Context) { c.Status(http.StatusOK) }
			r.GET("/api/v1/email-actions/:token", ok)
			r.POST("/api/v1/email-actions/:token", ok)
			r.POST("/api/v1/email-actions/:token/unsubscribe", ok)

			r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(tt.method, tt.path, nil))

			out := buf.String()
			if strings.Contains(out, token) {
				t.Fatalf("log contains the email action token: %s", out)
			}
			if !strings.Contains(out, "path="+tt.wantPath) {
				t.Fatalf("log path: want %q in %s", tt.wantPath, out)
			}
		})
	}
}
