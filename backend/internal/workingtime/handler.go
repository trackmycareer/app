package workingtime

import (
	"errors"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/trackmycareer/app/pkg/response"
)

const msgUnreadable = "Your working time could not be read. Enter days, hours and weeks as numbers."

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// Get returns the user's working time, falling back to the UK full time
// defaults. It never returns 404.
func (h *Handler) Get(c *gin.Context) {
	userID := c.MustGet("user_id").(uuid.UUID)

	wt, err := h.svc.Get(c.Request.Context(), userID)
	if err != nil {
		response.InternalError(c, err)
		return
	}
	response.OK(c, wt)
}

// Update replaces all three values. It records no gamification activity.
func (h *Handler) Update(c *gin.Context) {
	userID := c.MustGet("user_id").(uuid.UUID)

	var in Input
	if err := c.ShouldBindJSON(&in); err != nil {
		response.BadRequest(c, msgUnreadable)
		return
	}

	wt, err := h.svc.Update(c.Request.Context(), userID, in)
	if err != nil {
		var ve *ValidationError
		if errors.As(err, &ve) {
			response.BadRequest(c, ve.Message)
			return
		}
		response.InternalError(c, err)
		return
	}
	response.OK(c, wt)
}
