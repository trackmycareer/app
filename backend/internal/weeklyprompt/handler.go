package weeklyprompt

import (
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/trackmycareer/app/pkg/response"
)

// invalidLinkMessage is the same for every unusable token, so a response
// never tells an attacker which part was wrong.
const invalidLinkMessage = "This link is not valid."

// Handler serves the signed in weekly prompt routes.
type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// writeError maps service errors to responses.
func writeError(c *gin.Context, err error) {
	var (
		ve *ValidationError
		ce *ConflictError
	)
	switch {
	case errors.As(err, &ve):
		response.BadRequest(c, ve.Error())
	case errors.As(err, &ce):
		response.Error(c, http.StatusConflict, ce.Error())
	case errors.Is(err, ErrInvalidLink):
		response.NotFound(c, invalidLinkMessage)
	default:
		response.InternalError(c, err)
	}
}

func (h *Handler) Get(c *gin.Context) {
	userID := c.MustGet("user_id").(uuid.UUID)
	out, err := h.svc.Get(c.Request.Context(), userID, time.Now())
	if err != nil {
		writeError(c, err)
		return
	}
	response.OK(c, out)
}

func (h *Handler) Update(c *gin.Context) {
	userID := c.MustGet("user_id").(uuid.UUID)
	var req UpdateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, response.FormatBindingError(err))
		return
	}
	out, err := h.svc.Update(c.Request.Context(), userID, req, time.Now())
	if err != nil {
		writeError(c, err)
		return
	}
	response.OK(c, out)
}

func (h *Handler) Resume(c *gin.Context) {
	userID := c.MustGet("user_id").(uuid.UUID)
	out, err := h.svc.Resume(c.Request.Context(), userID, time.Now())
	if err != nil {
		writeError(c, err)
		return
	}
	response.OK(c, out)
}

func (h *Handler) Summary(c *gin.Context) {
	userID := c.MustGet("user_id").(uuid.UUID)
	out, err := h.svc.Summary(c.Request.Context(), userID, time.Now())
	if err != nil {
		writeError(c, err)
		return
	}
	response.OK(c, out)
}

func (h *Handler) DismissCard(c *gin.Context) {
	userID := c.MustGet("user_id").(uuid.UUID)
	until, err := h.svc.DismissCard(c.Request.Context(), userID, time.Now())
	if err != nil {
		writeError(c, err)
		return
	}
	response.OK(c, gin.H{"hidden_until": until})
}

func (h *Handler) DismissOffer(c *gin.Context) {
	userID := c.MustGet("user_id").(uuid.UUID)
	if err := h.svc.DismissOffer(c.Request.Context(), userID); err != nil {
		writeError(c, err)
		return
	}
	response.NoContent(c)
}
