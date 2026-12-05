package job

import (
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/trackmycareer/app/internal/gamification"
	"github.com/trackmycareer/app/pkg/response"
	"github.com/trackmycareer/app/pkg/types"
)

type Handler struct {
	svc          *Service
	gamification *gamification.Service
}

func NewHandler(svc *Service, gamificationSvc *gamification.Service) *Handler {
	return &Handler{svc: svc, gamification: gamificationSvc}
}

func (h *Handler) List(c *gin.Context) {
	userID := c.MustGet("user_id").(uuid.UUID)

	jobs, err := h.svc.List(c.Request.Context(), userID)
	if err != nil {
		response.InternalError(c, err)
		return
	}

	if jobs == nil {
		jobs = []Job{}
	}

	response.OK(c, jobs)
}

type createJobRequest struct {
	Company          string      `json:"company" binding:"required,max=255"`
	Title            string      `json:"title" binding:"required,max=255"`
	StartDate        types.Date  `json:"start_date" binding:"required"`
	EndDate          *types.Date `json:"end_date"`
	EmploymentType   string      `json:"employment_type" binding:"max=100"`
	TransitionType   *string     `json:"transition_type"`
	Location         *string     `json:"location"`
	WorkMode         string      `json:"work_mode" binding:"max=100"`
	Responsibilities *string     `json:"responsibilities"`
	Notes            *string     `json:"notes"`
	SortOrder        int         `json:"sort_order"`
	// Review is optional; absent or null means no review cycle.
	Review *reviewRequest `json:"review"`
}

// reviewRequest is the review cycle as the client sends it. NormaliseReview
// validates it.
type reviewRequest struct {
	Reminders bool        `json:"reminders"`
	Months    []int       `json:"months"`
	NextDate  *types.Date `json:"next_date"`
}

func (r *reviewRequest) toReview() Review {
	if r == nil {
		return EmptyReview()
	}
	return Review{Reminders: r.Reminders, Months: r.Months, NextDate: r.NextDate}
}

// writeServiceError maps service errors to responses.
func writeServiceError(c *gin.Context, err error) {
	var ve *ValidationError
	if errors.As(err, &ve) {
		response.BadRequest(c, ve.Error())
		return
	}
	if strings.Contains(err.Error(), "invalid employment_type") ||
		strings.Contains(err.Error(), "invalid transition_type") ||
		strings.Contains(err.Error(), "invalid work_mode") {
		response.BadRequest(c, err.Error())
		return
	}
	response.InternalError(c, err)
}

// clearZeroDate treats an empty date string (decoded as the zero date) as no
// date, which is what clients mean by it.
func clearZeroDate(d *types.Date) *types.Date {
	if d == nil || d.IsZero() {
		return nil
	}
	return d
}

func (h *Handler) Create(c *gin.Context) {
	userID := c.MustGet("user_id").(uuid.UUID)

	var req createJobRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, response.FormatBindingError(err))
		return
	}

	req.Company = strings.TrimSpace(req.Company)
	if req.Company == "" {
		response.BadRequest(c, "company is required")
		return
	}

	req.Title = strings.TrimSpace(req.Title)
	if req.Title == "" {
		response.BadRequest(c, "title is required")
		return
	}

	if req.Location != nil && len(*req.Location) > 255 {
		response.BadRequest(c, "location must be at most 255 characters")
		return
	}
	if req.Responsibilities != nil && len(*req.Responsibilities) > 10000 {
		response.BadRequest(c, "responsibilities must be at most 10000 characters")
		return
	}
	if req.Notes != nil && len(*req.Notes) > 5000 {
		response.BadRequest(c, "notes must be at most 5000 characters")
		return
	}

	review, err := NormaliseReview(req.Review.toReview(), time.Now())
	if err != nil {
		writeServiceError(c, err)
		return
	}

	j := Job{
		UserID:           userID,
		Company:          req.Company,
		Title:            req.Title,
		StartDate:        req.StartDate,
		EndDate:          clearZeroDate(req.EndDate),
		EmploymentType:   req.EmploymentType,
		TransitionType:   req.TransitionType,
		Location:         req.Location,
		WorkMode:         req.WorkMode,
		Responsibilities: req.Responsibilities,
		Notes:            req.Notes,
		SortOrder:        req.SortOrder,
		Review:           review,
	}

	if err := h.svc.Create(c.Request.Context(), &j); err != nil {
		writeServiceError(c, err)
		return
	}

	// Reload to get full record with timestamps
	created, err := h.svc.GetByID(c.Request.Context(), userID, j.ID)
	if err != nil {
		response.InternalError(c, err)
		return
	}

	awards, awardsErr := h.gamification.RecordActivity(c.Request.Context(), userID, "job_created", &j.ID)
	if awardsErr != nil {
		slog.Error("gamification recording failed", "error", awardsErr.Error(), "action", "job_created", "user_id", userID.String())
	}
	response.CreatedWithAwards(c, created, awards)
}

func (h *Handler) Get(c *gin.Context) {
	userID := c.MustGet("user_id").(uuid.UUID)

	jobID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid job ID")
		return
	}

	j, err := h.svc.GetByID(c.Request.Context(), userID, jobID)
	if err != nil {
		response.NotFound(c, "job not found")
		return
	}

	response.OK(c, j)
}

type updateJobRequest struct {
	Company   *string     `json:"company"`
	Title     *string     `json:"title"`
	StartDate *types.Date `json:"start_date"`
	// EndDate: absent leaves it unchanged, null (or "") clears it so a role
	// can be made current again.
	EndDate          optional[types.Date] `json:"end_date"`
	EmploymentType   *string              `json:"employment_type"`
	TransitionType   *string              `json:"transition_type"`
	Location         *string              `json:"location"`
	WorkMode         *string              `json:"work_mode"`
	Responsibilities *string              `json:"responsibilities"`
	Notes            *string              `json:"notes"`
	SortOrder        *int                 `json:"sort_order"`
	// Review: absent leaves it unchanged, an object replaces it, null resets
	// it to no review cycle.
	Review optional[reviewRequest] `json:"review"`
}

const (
	maxJobCompanyLen          = 255
	maxJobTitleLen            = 255
	maxJobLocationLen         = 255
	maxJobResponsibilitiesLen = 10000
	maxJobNotesLen            = 5000
)

func (h *Handler) Update(c *gin.Context) {
	userID := c.MustGet("user_id").(uuid.UUID)

	jobID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid job ID")
		return
	}

	existing, err := h.svc.GetByID(c.Request.Context(), userID, jobID)
	if err != nil {
		response.NotFound(c, "job not found")
		return
	}

	var req updateJobRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, response.FormatBindingError(err))
		return
	}

	if req.Company != nil {
		company := strings.TrimSpace(*req.Company)
		if company == "" {
			response.BadRequest(c, "company cannot be empty")
			return
		}
		if len(company) > maxJobCompanyLen {
			response.BadRequest(c, "company must be at most 255 characters")
			return
		}
		existing.Company = company
	}
	if req.Title != nil {
		title := strings.TrimSpace(*req.Title)
		if title == "" {
			response.BadRequest(c, "title cannot be empty")
			return
		}
		if len(title) > maxJobTitleLen {
			response.BadRequest(c, "title must be at most 255 characters")
			return
		}
		existing.Title = title
	}
	if req.StartDate != nil {
		existing.StartDate = *req.StartDate
	}
	if req.EndDate.Set {
		existing.EndDate = clearZeroDate(req.EndDate.Value)
	}
	if req.EmploymentType != nil {
		existing.EmploymentType = *req.EmploymentType
	}
	if req.TransitionType != nil {
		existing.TransitionType = req.TransitionType
	}
	if req.Location != nil {
		if len(*req.Location) > maxJobLocationLen {
			response.BadRequest(c, "location must be at most 255 characters")
			return
		}
		existing.Location = req.Location
	}
	if req.WorkMode != nil {
		existing.WorkMode = *req.WorkMode
	}
	if req.Responsibilities != nil {
		if len(*req.Responsibilities) > maxJobResponsibilitiesLen {
			response.BadRequest(c, "responsibilities must be at most 10000 characters")
			return
		}
		existing.Responsibilities = req.Responsibilities
	}
	if req.Notes != nil {
		if len(*req.Notes) > maxJobNotesLen {
			response.BadRequest(c, "notes must be at most 5000 characters")
			return
		}
		existing.Notes = req.Notes
	}
	if req.SortOrder != nil {
		existing.SortOrder = *req.SortOrder
	}
	if req.Review.Set {
		review, err := NormaliseReview(req.Review.Value.toReview(), time.Now())
		if err != nil {
			writeServiceError(c, err)
			return
		}
		existing.Review = review
	}

	if err := h.svc.Update(c.Request.Context(), &existing); err != nil {
		writeServiceError(c, err)
		return
	}

	// Reload to get updated timestamps
	updated, err := h.svc.GetByID(c.Request.Context(), userID, jobID)
	if err != nil {
		response.InternalError(c, err)
		return
	}

	awards, awardsErr := h.gamification.RecordActivity(c.Request.Context(), userID, "job_updated", &jobID)
	if awardsErr != nil {
		slog.Error("gamification recording failed", "error", awardsErr.Error(), "action", "job_updated", "user_id", userID.String())
	}
	response.OKWithAwards(c, updated, awards)
}

// DismissReviewDiscovery records "Not now" on the prompt to set review months
// for a role. 204, or 404 for a role the user does not own.
func (h *Handler) DismissReviewDiscovery(c *gin.Context) {
	userID := c.MustGet("user_id").(uuid.UUID)

	jobID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.NotFound(c, "job not found")
		return
	}

	if err := h.svc.DismissReviewDiscovery(c.Request.Context(), userID, jobID); err != nil {
		if errors.Is(err, ErrNotFound) {
			response.NotFound(c, "job not found")
			return
		}
		response.InternalError(c, err)
		return
	}

	response.NoContent(c)
}

func (h *Handler) Delete(c *gin.Context) {
	userID := c.MustGet("user_id").(uuid.UUID)

	jobID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid job ID")
		return
	}

	if err := h.svc.Delete(c.Request.Context(), userID, jobID); err != nil {
		response.NotFound(c, "job not found")
		return
	}

	response.NoContent(c)
}
