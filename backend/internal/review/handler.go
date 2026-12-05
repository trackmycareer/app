package review

import (
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/trackmycareer/app/pkg/response"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// Upcoming returns the next review per current role and the roles that could
// have review months set.
func (h *Handler) Upcoming(c *gin.Context) {
	userID := c.MustGet("user_id").(uuid.UUID)

	out, err := h.svc.Upcoming(c.Request.Context(), userID, time.Now())
	if err != nil {
		response.InternalError(c, err)
		return
	}
	response.OK(c, out)
}
