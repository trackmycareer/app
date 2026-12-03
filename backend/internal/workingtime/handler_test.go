package workingtime

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func testRouter(r *fakeRepo, userID uuid.UUID) *gin.Engine {
	gin.SetMode(gin.TestMode)
	h := NewHandler(NewService(r))
	e := gin.New()
	e.Use(func(c *gin.Context) { c.Set("user_id", userID) })
	e.GET("/working-time", h.Get)
	e.PUT("/working-time", h.Update)
	return e
}

type envelope struct {
	Data    *WorkingTime `json:"data"`
	Message string       `json:"message"`
}

func TestHandler(t *testing.T) {
	user := uuid.New()

	tests := []struct {
		name       string
		method     string
		body       string
		setup      func(*fakeRepo)
		wantStatus int
		wantData   *WorkingTime
		wantMsg    string
	}{
		{
			name: "get defaults", method: http.MethodGet,
			wantStatus: http.StatusOK, wantData: &Defaults,
		},
		{
			name: "get saved", method: http.MethodGet,
			setup:      func(r *fakeRepo) { r.rows[user] = storedRow{220, 14625, 44} },
			wantStatus: http.StatusOK, wantData: &WorkingTime{220, 1462.5, 44},
		},
		{
			name: "get repository failure", method: http.MethodGet,
			setup:      func(r *fakeRepo) { r.getErr = errors.New("boom") },
			wantStatus: http.StatusInternalServerError, wantMsg: "an internal error occurred",
		},
		{
			name: "put valid", method: http.MethodPut,
			body:       `{"days_per_year":220,"hours_per_year":1462.5,"weeks_per_year":44}`,
			wantStatus: http.StatusOK, wantData: &WorkingTime{220, 1462.5, 44},
		},
		{
			name: "put missing weeks", method: http.MethodPut,
			body:       `{"days_per_year":220,"hours_per_year":1462.5}`,
			wantStatus: http.StatusBadRequest, wantMsg: msgWeeksRequired,
		},
		{
			name: "put null days", method: http.MethodPut,
			body:       `{"days_per_year":null,"hours_per_year":1950,"weeks_per_year":52}`,
			wantStatus: http.StatusBadRequest, wantMsg: msgDaysRequired,
		},
		{
			name: "put fractional days", method: http.MethodPut,
			body:       `{"days_per_year":260.5,"hours_per_year":1950,"weeks_per_year":52}`,
			wantStatus: http.StatusBadRequest, wantMsg: msgDaysRange,
		},
		{
			name: "put two decimal hours", method: http.MethodPut,
			body:       `{"days_per_year":260,"hours_per_year":1950.25,"weeks_per_year":52}`,
			wantStatus: http.StatusBadRequest, wantMsg: msgHoursRange,
		},
		{
			name: "put string value", method: http.MethodPut,
			body:       `{"days_per_year":"260","hours_per_year":1950,"weeks_per_year":52}`,
			wantStatus: http.StatusBadRequest, wantMsg: msgUnreadable,
		},
		{
			name: "put malformed json", method: http.MethodPut,
			body:       `{"days_per_year":`,
			wantStatus: http.StatusBadRequest, wantMsg: msgUnreadable,
		},
		{
			name: "put empty body", method: http.MethodPut,
			wantStatus: http.StatusBadRequest, wantMsg: msgUnreadable,
		},
		{
			name: "put repository failure", method: http.MethodPut,
			body:       `{"days_per_year":260,"hours_per_year":1950,"weeks_per_year":52}`,
			setup:      func(r *fakeRepo) { r.upsertErr = errors.New("boom") },
			wantStatus: http.StatusInternalServerError, wantMsg: "an internal error occurred",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newFakeRepo()
			if tt.setup != nil {
				tt.setup(r)
			}
			req := httptest.NewRequest(tt.method, "/working-time", strings.NewReader(tt.body))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			testRouter(r, user).ServeHTTP(w, req)

			if w.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d (body %s)", w.Code, tt.wantStatus, w.Body.String())
			}
			var got envelope
			if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
				t.Fatalf("decoding body: %v", err)
			}
			if got.Message != tt.wantMsg {
				t.Errorf("message = %q, want %q", got.Message, tt.wantMsg)
			}
			switch {
			case tt.wantData == nil && got.Data != nil:
				t.Errorf("unexpected data %+v", *got.Data)
			case tt.wantData != nil && (got.Data == nil || *got.Data != *tt.wantData):
				t.Errorf("data = %+v, want %+v", got.Data, *tt.wantData)
			}
		})
	}
}

// The response must serialise hours as a plain JSON number with no trailing
// ".0" noise, matching what the frontend sends.
func TestHandlerJSONShape(t *testing.T) {
	w := httptest.NewRecorder()
	testRouter(newFakeRepo(), uuid.New()).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/working-time", nil))
	want := `{"data":{"days_per_year":260,"hours_per_year":1950,"weeks_per_year":52}}`
	if got := strings.TrimSpace(w.Body.String()); got != want {
		t.Errorf("body = %s, want %s", got, want)
	}
}
