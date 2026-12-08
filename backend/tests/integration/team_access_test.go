package integration_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/gin-gonic/gin"

	"github.com/agopalakrishnan/teams360/backend/application/services"
	"github.com/agopalakrishnan/teams360/backend/infrastructure/persistence/postgres"
	"github.com/agopalakrishnan/teams360/backend/interfaces/api/v1"
	"github.com/agopalakrishnan/teams360/backend/interfaces/middleware"
	"github.com/agopalakrishnan/teams360/backend/tests/testhelpers"
)

// Team access is decided from the database on every request. The JWT's teamIds
// claim is a login-time snapshot and must not grant access after an org sync
// moves a user between teams.
var _ = Describe("Integration: Team access follows the database, not the token", func() {
	var (
		db         *sql.DB
		router     *gin.Engine
		cleanup    func()
		jwtService *services.JWTService
	)

	tokenFor := func(userID, level string, teamIDs []string) string {
		pair, err := jwtService.GenerateTokenPair(context.Background(), userID, userID, userID+"@test.com", level, teamIDs)
		Expect(err).NotTo(HaveOccurred())
		return pair.AccessToken
	}

	get := func(path, token string) int {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		return w.Code
	}

	BeforeEach(func() {
		gin.SetMode(gin.TestMode)
		db, cleanup = testhelpers.SetupTestDatabase()
		jwtService = services.NewJWTService()

		router = gin.New()
		v1.SetupTeamRoutes(router, postgres.NewHealthCheckRepository(db), postgres.NewTeamRepository(db), jwtService)

		_, err := db.Exec(`
			INSERT INTO users (id, username, email, full_name, hierarchy_level_id) VALUES
				('ta_mgr',   'ta_mgr',   'ta_mgr@test.com',   'Mgr',   'level-3'),
				('ta_other', 'ta_other', 'ta_other@test.com', 'Other', 'level-3'),
				('ta_lead',  'ta_lead',  'ta_lead@test.com',  'Lead',  'level-4')`)
		Expect(err).NotTo(HaveOccurred())
		_, err = db.Exec(`
			INSERT INTO teams (id, name, team_lead_id) VALUES
				('ta_old', 'Old Pod', 'ta_lead'),
				('ta_new', 'New Pod', NULL)`)
		Expect(err).NotTo(HaveOccurred())
		_, err = db.Exec(`
			INSERT INTO team_supervisors (team_id, user_id, hierarchy_level_id, position)
			VALUES ('ta_old', 'ta_mgr', 'level-3', 1), ('ta_new', 'ta_other', 'level-3', 1)`)
		Expect(err).NotTo(HaveOccurred())
	})

	AfterEach(func() { cleanup() })

	It("lets an active member read member-level data but not lead-only data", func() {
		_, err := db.Exec(`INSERT INTO team_members (team_id, user_id, is_active) VALUES ('ta_new', 'ta_lead', true)`)
		Expect(err).NotTo(HaveOccurred())
		token := tokenFor("ta_lead", "level-4", nil)
		Expect(get("/api/v1/teams/ta_new/info", token)).To(Equal(http.StatusOK))
		Expect(get("/api/v1/teams/ta_new/sessions", token)).To(Equal(http.StatusForbidden))
	})

	It("denies a moved user the old team even though their token still lists it", func() {
		// Sync moved ta_lead: old membership deactivated, new one active. The
		// teams.team_lead_id on the old team is also stale (sync keeps it when
		// the provider omits the field).
		_, err := db.Exec(`
			INSERT INTO team_members (team_id, user_id, is_active) VALUES
				('ta_old', 'ta_lead', false), ('ta_new', 'ta_lead', true)`)
		Expect(err).NotTo(HaveOccurred())

		staleToken := tokenFor("ta_lead", "level-4", []string{"ta_old"})
		Expect(get("/api/v1/teams/ta_old/info", staleToken)).To(Equal(http.StatusForbidden))
		Expect(get("/api/v1/teams/ta_old/sessions", staleToken)).To(Equal(http.StatusForbidden))
		Expect(get("/api/v1/teams/ta_new/info", staleToken)).To(Equal(http.StatusOK))
	})

	It("scopes managers, directors and VPs to teams in their supervisor chain", func() {
		token := tokenFor("ta_mgr", "level-3", nil)
		Expect(get("/api/v1/teams/ta_old/sessions", token)).To(Equal(http.StatusOK))
		Expect(get("/api/v1/teams/ta_new/sessions", token)).To(Equal(http.StatusForbidden))
	})

	It("lets an admin read any team", func() {
		Expect(get("/api/v1/teams/ta_old/sessions", tokenFor("ta_admin", "level-admin", nil))).To(Equal(http.StatusOK))
	})

	// PodIQ Dev case: Anil leads Kabini and is a Developer on Mysuru; Shreyas
	// leads Mysuru and is a Developer on Kabini. Both are active members of
	// both pods. Their INT-era pods (same names, other ids) are inactive and
	// hold the old history.
	Describe("lead-only data follows the assigned lead, not membership", func() {
		BeforeEach(func() {
			teamRepo := postgres.NewTeamRepository(db)
			v1.SetupTeamDashboardRoutes(router, db, teamRepo, jwtService)

			_, err := db.Exec(`
				INSERT INTO users (id, username, email, full_name, hierarchy_level_id, reports_to) VALUES
					('ld_mgr',     'ld_mgr',     'ld_mgr@test.com',     'Mgr',     'level-3', NULL),
					('ld_anil',    'ld_anil',    'ld_anil@test.com',    'Anil',    'level-4', 'ld_mgr'),
					('ld_shreyas', 'ld_shreyas', 'ld_shreyas@test.com', 'Shreyas', 'level-4', 'ld_mgr'),
					('ld_dev',     'ld_dev',     'ld_dev@test.com',     'Dev',     'level-5', 'ld_anil'),
					('ld_outside', 'ld_outside', 'ld_outside@test.com', 'Outside', 'level-4', NULL)`)
			Expect(err).NotTo(HaveOccurred())
			_, err = db.Exec(`
				INSERT INTO teams (id, name, team_lead_id, is_active) VALUES
					('ld_kabini',     'Kabini', 'ld_anil',    true),
					('ld_mysuru',     'Mysuru', 'ld_shreyas', true),
					('ld_kabini_int', 'Kabini', 'ld_shreyas', false),
					('ld_mysuru_int', 'Mysuru', 'ld_anil',    false)`)
			Expect(err).NotTo(HaveOccurred())
			_, err = db.Exec(`
				INSERT INTO team_members (team_id, user_id, is_active) VALUES
					('ld_kabini', 'ld_anil', true), ('ld_kabini', 'ld_shreyas', true), ('ld_kabini', 'ld_dev', true),
					('ld_mysuru', 'ld_anil', true), ('ld_mysuru', 'ld_shreyas', true),
					('ld_kabini_int', 'ld_shreyas', false), ('ld_mysuru_int', 'ld_anil', false)`)
			Expect(err).NotTo(HaveOccurred())
			_, err = db.Exec(`
				INSERT INTO team_supervisors (team_id, user_id, hierarchy_level_id, position) VALUES
					('ld_kabini', 'ld_anil', 'level-4', 1),    ('ld_kabini', 'ld_mgr', 'level-3', 2),
					('ld_mysuru', 'ld_shreyas', 'level-4', 1), ('ld_mysuru', 'ld_mgr', 'level-3', 2)`)
			Expect(err).NotTo(HaveOccurred())
			_, err = db.Exec(`
				INSERT INTO health_check_sessions (id, team_id, user_id, date, assessment_period, completed)
				VALUES ('ld_int_s1', 'ld_mysuru_int', 'ld_anil', '2026-05-01', '2025 - 2nd Half', true)`)
			Expect(err).NotTo(HaveOccurred())
		})

		ledTeams := func(token string) []map[string]interface{} {
			req := httptest.NewRequest(http.MethodGet, "/api/v1/me/led-teams", nil)
			req.Header.Set("Authorization", "Bearer "+token)
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
			Expect(w.Code).To(Equal(http.StatusOK))
			var body struct {
				Teams []map[string]interface{} `json:"teams"`
			}
			Expect(json.Unmarshal(w.Body.Bytes(), &body)).To(Succeed())
			return body.Teams
		}
		ids := func(teams []map[string]interface{}) []string {
			out := make([]string, len(teams))
			for i, t := range teams {
				out[i] = t["id"].(string)
			}
			return out
		}

		It("lists only the pods each lead is assigned to, active first", func() {
			anil := ledTeams(tokenFor("ld_anil", "level-4", []string{"ld_kabini", "ld_mysuru"}))
			Expect(ids(anil)).To(Equal([]string{"ld_kabini", "ld_mysuru_int"}))
			Expect(anil[0]["isActive"]).To(BeTrue())
			Expect(anil[1]["isActive"]).To(BeFalse())

			shreyas := ledTeams(tokenFor("ld_shreyas", "level-4", []string{"ld_kabini", "ld_mysuru"}))
			Expect(ids(shreyas)).To(Equal([]string{"ld_mysuru", "ld_kabini_int"}))
		})

		It("gives each lead their own pod's dashboard and denies the pod they are only a Developer on", func() {
			anil := tokenFor("ld_anil", "level-4", nil)
			Expect(get("/api/v1/teams/ld_kabini/dashboard/health-summary", anil)).To(Equal(http.StatusOK))
			Expect(get("/api/v1/teams/ld_mysuru/dashboard/health-summary", anil)).To(Equal(http.StatusForbidden))
			Expect(get("/api/v1/teams/ld_mysuru/dashboard/individual-responses", anil)).To(Equal(http.StatusForbidden))

			shreyas := tokenFor("ld_shreyas", "level-4", nil)
			Expect(get("/api/v1/teams/ld_mysuru/dashboard/health-summary", shreyas)).To(Equal(http.StatusOK))
			Expect(get("/api/v1/teams/ld_kabini/dashboard/health-summary", shreyas)).To(Equal(http.StatusForbidden))
		})

		It("keeps normal Developer access: member-level info yes, lead-only data no", func() {
			for _, who := range []string{"ld_anil", "ld_shreyas"} {
				Expect(get("/api/v1/teams/ld_mysuru/info", tokenFor(who, "level-4", nil))).To(Equal(http.StatusOK))
				Expect(get("/api/v1/teams/ld_kabini/info", tokenFor(who, "level-4", nil))).To(Equal(http.StatusOK))
			}
			dev := tokenFor("ld_dev", "level-5", nil)
			Expect(get("/api/v1/teams/ld_kabini/info", dev)).To(Equal(http.StatusOK))
			Expect(get("/api/v1/teams/ld_kabini/sessions", dev)).To(Equal(http.StatusForbidden))
			Expect(get("/api/v1/teams/ld_kabini/dashboard/health-summary", dev)).To(Equal(http.StatusForbidden))
		})

		It("lets the reporting chain read lead-only data", func() {
			mgr := tokenFor("ld_mgr", "level-3", nil)
			Expect(get("/api/v1/teams/ld_kabini/dashboard/health-summary", mgr)).To(Equal(http.StatusOK))
			Expect(get("/api/v1/teams/ld_mysuru/sessions", mgr)).To(Equal(http.StatusOK))
		})

		It("denies unrelated users lead-only data", func() {
			outside := tokenFor("ld_outside", "level-4", nil)
			Expect(get("/api/v1/teams/ld_kabini/dashboard/health-summary", outside)).To(Equal(http.StatusForbidden))
			Expect(get("/api/v1/teams/ld_mysuru_int/dashboard/health-summary", outside)).To(Equal(http.StatusForbidden))
			Expect(ledTeams(outside)).To(BeEmpty())
		})

		It("keeps inactive history readable by the lead it belonged to, and only them", func() {
			Expect(get("/api/v1/teams/ld_mysuru_int/dashboard/health-summary", tokenFor("ld_anil", "level-4", nil))).To(Equal(http.StatusOK))
			Expect(get("/api/v1/teams/ld_mysuru_int/sessions", tokenFor("ld_anil", "level-4", nil))).To(Equal(http.StatusOK))
			Expect(get("/api/v1/teams/ld_mysuru_int/dashboard/health-summary", tokenFor("ld_shreyas", "level-4", nil))).To(Equal(http.StatusForbidden))
		})
	})

	Describe("manager routes follow the reporting tree", func() {
		BeforeEach(func() {
			// ta_vp -> ta_dir -> ta_mgr2 ;  ta_vp2 -> ta_mgr3
			_, err := db.Exec(`
				INSERT INTO users (id, username, email, full_name, hierarchy_level_id, reports_to) VALUES
					('ta_vp',   'ta_vp',   'ta_vp@test.com',   'VP',   'level-1', NULL),
					('ta_vp2',  'ta_vp2',  'ta_vp2@test.com',  'VP2',  'level-1', NULL),
					('ta_dir',  'ta_dir',  'ta_dir@test.com',  'Dir',  'level-2', 'ta_vp'),
					('ta_mgr2', 'ta_mgr2', 'ta_mgr2@test.com', 'Mgr2', 'level-3', 'ta_dir'),
					('ta_mgr3', 'ta_mgr3', 'ta_mgr3@test.com', 'Mgr3', 'level-3', 'ta_vp2')`)
			Expect(err).NotTo(HaveOccurred())

			router = gin.New()
			g := router.Group("/api/v1/managers/:managerId")
			g.Use(middleware.JWTAuthMiddleware(jwtService), middleware.SubordinateOrSelfMiddleware("managerId", db))
			g.GET("/ping", func(c *gin.Context) { c.Status(http.StatusOK) })
		})

		It("lets a VP open anyone below them, at any depth, and themselves", func() {
			token := tokenFor("ta_vp", "level-1", nil)
			Expect(get("/api/v1/managers/ta_dir/ping", token)).To(Equal(http.StatusOK))
			Expect(get("/api/v1/managers/ta_mgr2/ping", token)).To(Equal(http.StatusOK))
			Expect(get("/api/v1/managers/ta_vp/ping", token)).To(Equal(http.StatusOK))
		})

		It("blocks a VP or director from someone outside their tree", func() {
			Expect(get("/api/v1/managers/ta_mgr3/ping", tokenFor("ta_vp", "level-1", nil))).To(Equal(http.StatusForbidden))
			Expect(get("/api/v1/managers/ta_vp2/ping", tokenFor("ta_dir", "level-2", nil))).To(Equal(http.StatusForbidden))
		})

		It("keeps managers on their own data", func() {
			token := tokenFor("ta_mgr2", "level-3", nil)
			Expect(get("/api/v1/managers/ta_mgr2/ping", token)).To(Equal(http.StatusOK))
			Expect(get("/api/v1/managers/ta_mgr3/ping", token)).To(Equal(http.StatusForbidden))
		})
	})
})
