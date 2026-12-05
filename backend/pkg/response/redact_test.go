package response

import (
	"bytes"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// A 500 on a token route must not write the token to the error log.
func TestInternalErrorRedactsTokenPaths(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const token = "AbCdEfGhIjKlMnOpQrStUvWxYz0123456789-_AbCdE"

	tests := []struct {
		name     string
		route    string
		path     string
		wantPath string
	}{
		{"email action", "/api/v1/email-actions/:token", "/api/v1/email-actions/" + token, "/api/v1/email-actions/:token"},
		{"one-click", "/api/v1/email-actions/:token/unsubscribe", "/api/v1/email-actions/" + token + "/unsubscribe", "/api/v1/email-actions/:token/unsubscribe"},
		{"share link", "/api/v1/shared/:token", "/api/v1/shared/" + token, "/api/v1/shared/:token"},
		{"ordinary route keeps its path", "/api/v1/jobs/:id", "/api/v1/jobs/abc", "/api/v1/jobs/abc"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			prev := slog.Default()
			slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
			t.Cleanup(func() { slog.SetDefault(prev) })

			r := gin.New()
			r.GET(tt.route, func(c *gin.Context) { InternalError(c, errors.New("boom")) })
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, tt.path, nil))

			if w.Code != http.StatusInternalServerError {
				t.Fatalf("status = %d", w.Code)
			}
			out := buf.String()
			if strings.Contains(out, token) {
				t.Fatalf("error log contains the token: %s", out)
			}
			if !strings.Contains(out, "path="+tt.wantPath) {
				t.Fatalf("want path %q in %s", tt.wantPath, out)
			}
		})
	}
}
