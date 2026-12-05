package response

import (
	"strings"

	"github.com/gin-gonic/gin"
)

// tokenPathPrefixes are routes that carry a bearer secret in the path: share
// links and the email action links. Logs must never record their raw paths.
var tokenPathPrefixes = []string{"/api/v1/shared/", "/api/v1/email-actions/"}

// LogPath returns the request path that is safe to log. For token routes it
// is the matched route pattern, or the prefix plus ":redacted" when no route
// matched.
func LogPath(c *gin.Context) string {
	path := c.Request.URL.Path
	for _, prefix := range tokenPathPrefixes {
		if strings.HasPrefix(path, prefix) {
			if full := c.FullPath(); full != "" {
				return full
			}
			return prefix + ":redacted"
		}
	}
	return path
}
