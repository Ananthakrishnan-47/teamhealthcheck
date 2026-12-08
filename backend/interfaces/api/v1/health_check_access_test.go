package v1_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/agopalakrishnan/teams360/backend/application/services"
	"github.com/agopalakrishnan/teams360/backend/domain/healthcheck"
	v1 "github.com/agopalakrishnan/teams360/backend/interfaces/api/v1"
	"github.com/agopalakrishnan/teams360/backend/interfaces/dto"
)

// --- Submitting to an inactive pod -------------------------------------------------------

// inactiveTeamRepo reports team status only. Any other repository call hits the embedded nil
// interface and panics, which fails the test: the inactive check must stop the submission
// before anything is read or written.
type inactiveTeamRepo struct {
	healthcheck.Repository
	active bool
	err    error
}

func (r *inactiveTeamRepo) IsTeamActive(context.Context, string) (bool, bool, error) {
	return r.active, true, r.err
}

func submit(t *testing.T, repo healthcheck.Repository, surveyType string, completed bool) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	h := v1.NewHealthCheckHandler(repo, nil, nil)
	r := gin.New()
	r.POST("/health-checks", h.SubmitHealthCheck)

	body := `{"teamId":"kabini","userId":"lead","date":"2026-01-15T10:00:00Z","assessmentPeriod":"2026 H1","surveyType":"` +
		surveyType + `","completed":` + map[bool]string{true: "true", false: "false"}[completed] + `,
		"responses":[{"dimensionId":"mission","score":3,"trend":"stable"}]}`
	req := httptest.NewRequest(http.MethodPost, "/health-checks", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestSubmitHealthCheckRejectsAnInactivePod(t *testing.T) {
	cases := []struct {
		name       string
		surveyType string
		completed  bool
	}{
		{"post-workshop survey", "post_workshop", true},
		{"individual survey", "individual", true},
		{"draft", "individual", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := submit(t, &inactiveTeamRepo{active: false}, tc.surveyType, tc.completed)

			if w.Code != http.StatusConflict {
				t.Fatalf("status = %d, want 409; body %s", w.Code, w.Body.String())
			}
			var resp dto.ErrorResponse
			if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
				t.Fatalf("decode: %v", err)
			}
			if resp.Code != healthcheck.CodeTeamInactive {
				t.Errorf("code = %q, want %q", resp.Code, healthcheck.CodeTeamInactive)
			}
		})
	}
}

func TestSubmitHealthCheckReportsAFailedTeamStatusLookupAsAServerError(t *testing.T) {
	w := submit(t, &inactiveTeamRepo{err: errors.New("pq: connection reset by peer")}, "post_workshop", true)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500; body %s", w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), "pq:") {
		t.Errorf("database detail leaked to the client: %s", w.Body.String())
	}
}

// --- Reading sessions --------------------------------------------------------------------

// sessionsRepo serves one stored session for team "kabini", written by "author".
type sessionsRepo struct {
	healthcheck.Repository
}

var storedSession = &healthcheck.HealthCheckSession{
	ID: "s1", TeamID: "kabini", UserID: "author", Date: "2026-01-15",
	AssessmentPeriod: "2026 H1", SurveyType: healthcheck.SurveyTypeIndividual, Completed: true,
	Responses: []healthcheck.HealthCheckResponse{{DimensionID: "mission", Score: 1, Trend: "stable"}},
}

func (sessionsRepo) FindByID(_ context.Context, id string) (*healthcheck.HealthCheckSession, error) {
	if id == storedSession.ID {
		return storedSession, nil
	}
	return nil, errors.New("session not found")
}

func (sessionsRepo) FindByTeamID(context.Context, string) ([]*healthcheck.HealthCheckSession, error) {
	return []*healthcheck.HealthCheckSession{storedSession}, nil
}

// leadsOnly grants lead access to Kabini to "lead" and "manager" (its supervisor chain).
type leadsOnly struct{}

func (leadsOnly) CanReadMemberData(_ context.Context, teamID, userID string) (bool, error) {
	return teamID == "kabini" && (userID == "lead" || userID == "manager" || userID == "author" || userID == "member"), nil
}

func (leadsOnly) CanReadLeadData(_ context.Context, teamID, userID string) (bool, error) {
	return teamID == "kabini" && (userID == "lead" || userID == "manager"), nil
}

func get(t *testing.T, path, userID, level string) int {
	t.Helper()
	gin.SetMode(gin.TestMode)
	jwtService := services.NewJWTService()
	router := gin.New()
	v1.SetupHealthCheckRoutes(router, sessionsRepo{}, nil, jwtService, nil, leadsOnly{})

	tokens, err := jwtService.GenerateTokenPair(context.Background(), userID, userID, userID+"@test.com", level, []string{"kabini"})
	if err != nil {
		t.Fatalf("token: %v", err)
	}
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Header.Set("Authorization", "Bearer "+tokens.AccessToken)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w.Code
}

func TestTeamSessionsAreReadableOnlyByTheLeadAndReportingChain(t *testing.T) {
	cases := []struct {
		user, level string
		want        int
	}{
		{"lead", "level-4", http.StatusOK},
		{"manager", "level-3", http.StatusOK},
		{"admin", "level-admin", http.StatusOK},
		// A member of the pod (its JWT even lists the team) still may not read everyone's answers.
		{"member", "level-5", http.StatusForbidden},
		// Someone from another pod, and a VP outside the chain: role alone grants nothing.
		{"outsider", "level-5", http.StatusForbidden},
		{"other-vp", "level-1", http.StatusForbidden},
	}
	for _, tc := range cases {
		t.Run(tc.user, func(t *testing.T) {
			if got := get(t, "/api/v1/health-checks/team/kabini", tc.user, tc.level); got != tc.want {
				t.Errorf("status = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestOneSessionIsReadableByItsAuthorTheLeadAndReportingChain(t *testing.T) {
	cases := []struct {
		user, level string
		want        int
	}{
		{"author", "level-5", http.StatusOK},
		{"lead", "level-4", http.StatusOK},
		{"manager", "level-3", http.StatusOK},
		{"admin", "level-admin", http.StatusOK},
		{"member", "level-5", http.StatusForbidden},
		{"outsider", "level-5", http.StatusForbidden},
		{"other-vp", "level-1", http.StatusForbidden},
	}
	for _, tc := range cases {
		t.Run(tc.user, func(t *testing.T) {
			if got := get(t, "/api/v1/health-checks/s1", tc.user, tc.level); got != tc.want {
				t.Errorf("status = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestOneSessionStillReturns404WhenItDoesNotExist(t *testing.T) {
	if got := get(t, "/api/v1/health-checks/missing", "lead", "level-4"); got != http.StatusNotFound {
		t.Errorf("status = %d, want 404", got)
	}
}
