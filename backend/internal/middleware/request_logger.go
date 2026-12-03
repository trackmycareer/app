package middleware

import (
	"log/slog"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// RequestLogger returns a Gin middleware that logs each request using slog.
func RequestLogger() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		duration := time.Since(start)

		// Share link tokens are bearer secrets carried in the path, so log the
		// route pattern instead of the raw path for those requests.
		path := c.Request.URL.Path
		if strings.HasPrefix(path, "/api/v1/shared/") {
			path = c.FullPath()
			if path == "" {
				path = "/api/v1/shared/:redacted"
			}
		}

		slog.Info("request",
			"method", c.Request.Method,
			"path", path,
			"status", c.Writer.Status(),
			"duration_ms", duration.Milliseconds(),
			"client_ip", c.ClientIP(),
		)
	}
}
