package packet

import (
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/trackmycareer/app/internal/auth"
	"github.com/trackmycareer/app/pkg/response"
)

// unavailableMessage is the one body every viewer failure returns.
const unavailableMessage = "not found"

// TokenValidator validates an access token. *auth.JWTManager satisfies it.
type TokenValidator interface {
	ValidateToken(tokenString string) (*auth.Claims, error)
}

type Handler struct {
	svc            *Service
	tokens         TokenValidator
	allowedOrigins map[string]bool
}

// NewHandler builds the handler. allowedOrigins is the comma separated
// ALLOWED_ORIGINS list; frontendURL is always allowed too. Any other Origin on
// a viewer request (in practice, a user's custom domain) is refused.
func NewHandler(svc *Service, tokens TokenValidator, allowedOrigins, frontendURL string) *Handler {
	origins := map[string]bool{}
	for _, o := range strings.Split(allowedOrigins, ",") {
		if o = strings.TrimRight(strings.TrimSpace(o), "/"); o != "" {
			origins[o] = true
		}
	}
	if u, err := url.Parse(frontendURL); err == nil && u.Scheme != "" && u.Host != "" {
		origins[u.Scheme+"://"+u.Host] = true
	}
	return &Handler{svc: svc, tokens: tokens, allowedOrigins: origins}
}

func parseID(c *gin.Context, name string) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param(name))
	if err != nil {
		response.NotFound(c, "packet not found")
		return uuid.Nil, false
	}
	return id, true
}

// writeError maps service errors onto the contract's status codes.
func writeError(c *gin.Context, err error, notFoundMsg string) {
	var ve *ValidationError
	switch {
	case errors.As(err, &ve):
		response.Error(c, http.StatusUnprocessableEntity, ve.Error())
	case errors.Is(err, ErrNotFound):
		response.NotFound(c, notFoundMsg)
	default:
		response.InternalError(c, err)
	}
}

/* -------------------------------- packets -------------------------------- */

func (h *Handler) List(c *gin.Context) {
	userID := c.MustGet("user_id").(uuid.UUID)
	out, err := h.svc.List(c.Request.Context(), userID)
	if err != nil {
		response.InternalError(c, err)
		return
	}
	response.OK(c, out)
}

func (h *Handler) Source(c *gin.Context) {
	userID := c.MustGet("user_id").(uuid.UUID)
	var roleID *uuid.UUID
	if raw := c.Query("job_id"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			response.BadRequest(c, "invalid job_id")
			return
		}
		roleID = &id
	}
	out, err := h.svc.Source(c.Request.Context(), userID, c.Query("from"), c.Query("to"), roleID)
	if err != nil {
		writeError(c, err, "not found")
		return
	}
	response.OK(c, out)
}

func (h *Handler) Get(c *gin.Context) {
	userID := c.MustGet("user_id").(uuid.UUID)
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	out, err := h.svc.Get(c.Request.Context(), userID, id)
	if err != nil {
		writeError(c, err, "packet not found")
		return
	}
	response.OK(c, out)
}

func (h *Handler) Create(c *gin.Context) {
	userID := c.MustGet("user_id").(uuid.UUID)
	var req WriteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request body")
		return
	}
	out, err := h.svc.Create(c.Request.Context(), userID, req)
	if err != nil {
		writeError(c, err, "packet not found")
		return
	}
	response.Created(c, out)
}

func (h *Handler) Update(c *gin.Context) {
	userID := c.MustGet("user_id").(uuid.UUID)
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	var req WriteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request body")
		return
	}
	out, err := h.svc.Update(c.Request.Context(), userID, id, req)
	if err != nil {
		writeError(c, err, "packet not found")
		return
	}
	response.OK(c, out)
}

func (h *Handler) Delete(c *gin.Context) {
	userID := c.MustGet("user_id").(uuid.UUID)
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	if err := h.svc.Delete(c.Request.Context(), userID, id); err != nil {
		writeError(c, err, "packet not found")
		return
	}
	response.NoContent(c)
}

/* --------------------------------- links --------------------------------- */

type createLinkRequest struct {
	Label         string `json:"label"`
	ExpiresInDays int    `json:"expires_in_days"`
}

type extendLinkRequest struct {
	ExpiresInDays int `json:"expires_in_days"`
}

func (h *Handler) ListLinks(c *gin.Context) {
	userID := c.MustGet("user_id").(uuid.UUID)
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	out, err := h.svc.ListLinks(c.Request.Context(), userID, id)
	if err != nil {
		writeError(c, err, "packet not found")
		return
	}
	response.OK(c, out)
}

func (h *Handler) CreateLink(c *gin.Context) {
	userID := c.MustGet("user_id").(uuid.UUID)
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	var req createLinkRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request body")
		return
	}
	out, err := h.svc.CreateLink(c.Request.Context(), userID, id, req.Label, req.ExpiresInDays)
	if err != nil {
		writeError(c, err, "packet not found")
		return
	}
	response.Created(c, out)
}

func (h *Handler) ExtendLink(c *gin.Context) {
	userID := c.MustGet("user_id").(uuid.UUID)
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	linkID, ok := parseID(c, "linkId")
	if !ok {
		return
	}
	var req extendLinkRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request body")
		return
	}
	out, err := h.svc.ExtendLink(c.Request.Context(), userID, id, linkID, req.ExpiresInDays)
	if err != nil {
		writeError(c, err, "share link not found")
		return
	}
	response.OK(c, out)
}

func (h *Handler) RevokeLink(c *gin.Context) {
	userID := c.MustGet("user_id").(uuid.UUID)
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	linkID, ok := parseID(c, "linkId")
	if !ok {
		return
	}
	out, err := h.svc.RevokeLink(c.Request.Context(), userID, id, linkID)
	if err != nil {
		writeError(c, err, "share link not found")
		return
	}
	response.OK(c, out)
}

/* --------------------------------- viewer -------------------------------- */

// ViewerHeaders keeps shared packets out of search indexes, caches and
// Referer headers. It runs before the rate limiter so 429s carry them too.
func ViewerHeaders() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		c.Header("X-Robots-Tag", "noindex, nofollow")
		c.Header("Referrer-Policy", "no-referrer")
		c.Next()
	}
}

func (h *Handler) originAllowed(c *gin.Context) bool {
	origin := strings.TrimRight(c.GetHeader("Origin"), "/")
	return origin == "" || h.allowedOrigins[origin]
}

// optionalViewer returns the signed in user's id when a valid access token is
// present. Every problem with the header is treated as an anonymous reader.
func (h *Handler) optionalViewer(c *gin.Context) *uuid.UUID {
	header := c.GetHeader("Authorization")
	parts := strings.SplitN(header, " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "bearer") || h.tokens == nil {
		return nil
	}
	claims, err := h.tokens.ValidateToken(strings.TrimSpace(parts[1]))
	if err != nil || claims == nil || claims.TokenType == "mfa_pending" {
		return nil
	}
	id := claims.UserID
	return &id
}

// logViewerError logs without the request path, which contains the token.
func logViewerError(c *gin.Context, err error) {
	slog.Error("shared packet error", "error", err.Error(), "method", c.Request.Method, "route", c.FullPath())
}

// View serves GET /shared/:token. Every failure, including a database error,
// is the same 404 so the response never reveals anything about the token.
func (h *Handler) View(c *gin.Context) {
	out, err := h.svc.View(c.Request.Context(), c.Param("token"), h.originAllowed(c))
	if err != nil {
		if !errors.Is(err, ErrUnavailable) {
			logViewerError(c, err)
		}
		response.NotFound(c, unavailableMessage)
		return
	}
	response.OK(c, out)
}

// Opened serves POST /shared/:token/opened. It always answers 204.
func (h *Handler) Opened(c *gin.Context) {
	if err := h.svc.RecordOpen(c.Request.Context(), c.Param("token"), h.optionalViewer(c), h.originAllowed(c)); err != nil {
		logViewerError(c, err)
	}
	response.NoContent(c)
}
