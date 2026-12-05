package search

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/trackmycareer/app/pkg/response"
)

// statusClientClosed is the status recorded when the client aborted the
// request before it finished. The palette aborts superseded requests on every
// keystroke, so these are routine and are not logged as errors.
const statusClientClosed = 499

// requestTimeout bounds a whole search request. Each database call also has
// its own dbTimeout, but a request makes up to three of them in turn, so
// without this a slow request could take three times as long to reach its 503.
const requestTimeout = dbTimeout

type searcher interface {
	Palette(ctx context.Context, userID uuid.UUID, rawQ string) (PaletteResult, error)
	Results(ctx context.Context, userID uuid.UUID, rp ResultsParams) (ResultsPage, error)
}

type Handler struct {
	service searcher
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

// Palette handles GET /api/v1/search?q=. It returns the top 5 matches of
// every type, in the fixed type order, with counts per type.
//
// Search terms are private: this handler never logs q, error messages never
// echo it, and the response is not cached.
func (h *Handler) Palette(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	userID := c.MustGet("user_id").(uuid.UUID)
	ctx, cancel := context.WithTimeout(c.Request.Context(), requestTimeout)
	defer cancel()
	res, err := h.service.Palette(ctx, userID, c.Query("q"))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.OK(c, res)
}

// Results handles GET /api/v1/search/results with q, type, date_from,
// date_to, category, tag, sort, limit and offset. It returns one page of one
// type and, on the first page, the match count of every type.
func (h *Handler) Results(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	userID := c.MustGet("user_id").(uuid.UUID)
	rp := ResultsParams{
		Q:        c.Query("q"),
		Type:     c.Query("type"),
		DateFrom: c.Query("date_from"),
		DateTo:   c.Query("date_to"),
		Category: c.Query("category"),
		Tag:      c.Query("tag"),
		Sort:     c.Query("sort"),
		Limit:    c.Query("limit"),
		Offset:   c.Query("offset"),
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), requestTimeout)
	defer cancel()
	res, err := h.service.Results(ctx, userID, rp)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.OK(c, res)
}

// Recover catches panics on the search routes before gin.Recovery does.
// gin.Recovery writes the raw request line, query string included, to stderr
// when it recovers a panic in debug mode (and for broken connections in any
// mode), which would put search terms in the logs. This logs the path, the
// panic's type and the stack only. Go stack traces show arguments as raw
// words (pointers, lengths, integers), never the contents of a string.
func Recover() gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			rec := recover()
			if rec == nil {
				return
			}
			c.Abort()
			if err, ok := rec.(error); ok && errors.Is(err, http.ErrAbortHandler) {
				return
			}
			slog.Error("panic recovered",
				"method", c.Request.Method,
				"path", response.LogPath(c),
				"panic_type", fmt.Sprintf("%T", rec),
				"stack", string(debug.Stack()),
			)
			if !c.Writer.Written() {
				response.Error(c, http.StatusInternalServerError, "an internal error occurred")
			}
		}()
		c.Next()
	}
}

// fail maps service errors to responses. Errors from the repository are
// already stripped of anything that could contain the query text, and
// response.InternalError logs the path without the query string.
func (h *Handler) fail(c *gin.Context, err error) {
	var ve *ValidationError
	switch {
	case errors.As(err, &ve):
		response.BadRequest(c, ve.Message)
	case errors.Is(err, context.DeadlineExceeded):
		slog.Warn("search timed out", "method", c.Request.Method, "path", response.LogPath(c))
		response.Error(c, http.StatusServiceUnavailable, "search is unavailable, try again")
	case errors.Is(err, context.Canceled) && c.Request.Context().Err() != nil:
		c.AbortWithStatus(statusClientClosed)
	default:
		response.InternalError(c, err)
	}
}
