package weeklyprompt

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/trackmycareer/app/internal/emailtoken"
	"github.com/trackmycareer/app/pkg/response"
)

// maxActionBody caps the token endpoints' request bodies. A real one-click
// POST body is 26 bytes.
const maxActionBody = 4 << 10

// PublicHandler serves /email-actions/:token. Nothing here signs anyone in or
// reveals the account's email address.
type PublicHandler struct {
	svc *Service
}

func NewPublicHandler(svc *Service) *PublicHandler {
	return &PublicHandler{svc: svc}
}

// PublicHeaders stops caches, referrers and search engines holding on to the
// token in these URLs. It runs before the rate limiter so 429s carry it too.
func PublicHeaders() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		c.Header("Referrer-Policy", "no-referrer")
		c.Header("X-Robots-Tag", "noindex, nofollow")
		c.Next()
	}
}

func capBody(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxActionBody)
}

// Status is GET /email-actions/:token. It never changes anything: link
// scanners in corporate mail fetch these URLs.
func (h *PublicHandler) Status(c *gin.Context) {
	out, err := h.svc.EmailStatus(c.Request.Context(), c.Param("token"))
	if err != nil {
		writeError(c, err)
		return
	}
	response.OK(c, out)
}

type actRequest struct {
	Action string `json:"action"`
}

// Act is POST /email-actions/:token with {"action": "..."}.
func (h *PublicHandler) Act(c *gin.Context) {
	capBody(c)
	var req actRequest
	if err := c.ShouldBindJSON(&req); err != nil || !ValidAction(req.Action) {
		response.BadRequest(c, "action must be one of: turn_off, turn_on, resume, pause")
		return
	}
	out, err := h.svc.ApplyEmailAction(c.Request.Context(), c.Param("token"), req.Action)
	if err != nil {
		writeError(c, err)
		return
	}
	response.OK(c, out)
}

// RedirectToPage is GET on the List-Unsubscribe URL, for clients that open it
// in a browser. It sends the reader to the confirmation page and changes
// nothing.
func (h *PublicHandler) RedirectToPage(c *gin.Context) {
	token := c.Param("token")
	if !emailtoken.WellFormed(token) {
		response.NotFound(c, invalidLinkMessage)
		return
	}
	c.Redirect(http.StatusSeeOther, h.svc.RedirectPath(token))
}

// OneClick is the RFC 8058 one-click unsubscribe POST that mail providers
// send. The body must be a form holding List-Unsubscribe=One-Click.
func (h *PublicHandler) OneClick(c *gin.Context) {
	token := c.Param("token")
	if !emailtoken.WellFormed(token) {
		response.NotFound(c, invalidLinkMessage)
		return
	}

	capBody(c)
	switch c.ContentType() {
	case "application/x-www-form-urlencoded", "multipart/form-data":
	default:
		response.BadRequest(c, "List-Unsubscribe=One-Click is required")
		return
	}
	// PostForm reads the body only, never the query string.
	if c.PostForm("List-Unsubscribe") != "One-Click" {
		response.BadRequest(c, "List-Unsubscribe=One-Click is required")
		return
	}

	if err := h.svc.OneClickUnsubscribe(c.Request.Context(), token); err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "You will no longer receive the weekly prompt."})
}
