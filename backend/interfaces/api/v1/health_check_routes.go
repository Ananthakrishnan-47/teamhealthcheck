package v1

import (
	"github.com/gin-gonic/gin"

	"github.com/agopalakrishnan/teams360/backend/application/services"
	"github.com/agopalakrishnan/teams360/backend/domain/healthcheck"
	"github.com/agopalakrishnan/teams360/backend/domain/organization"
	"github.com/agopalakrishnan/teams360/backend/interfaces/middleware"
)

// SetupHealthCheckRoutes registers health check routes with repository injection
// All routes require JWT authentication
//
// teamAccess decides who may read a team's sessions (its assigned lead, its supervisor
// chain, or a system admin). It is required: a nil checker would leave every team's
// responses readable by any logged-in user.
func SetupHealthCheckRoutes(router *gin.Engine, healthCheckRepo healthcheck.Repository, orgRepo organization.Repository, jwtService *services.JWTService, notificationService *services.NotificationService, teamAccess middleware.TeamAccessChecker) {
	handler := NewHealthCheckHandler(healthCheckRepo, orgRepo, notificationService)
	handler.teamAccess = teamAccess

	// Health check routes - all require authentication
	healthChecks := router.Group("/api/v1")
	healthChecks.Use(middleware.JWTAuthMiddleware(jwtService))
	{
		healthChecks.POST("/health-checks", handler.SubmitHealthCheck)
		healthChecks.GET("/health-dimensions", handler.GetHealthDimensions)
		healthChecks.GET("/health-checks/:id", handler.GetHealthCheckByID)
		// Using /health-checks/team/:id to avoid conflict with /teams/:id
		healthChecks.GET("/health-checks/team/:id", middleware.LeadAccessMiddleware("id", teamAccess), handler.GetTeamHealthChecks)

		// Team submission status for post-workshop surveys
		healthChecks.GET("/teams/:teamId/submission-status", handler.GetTeamSubmissionStatus)

		// Pre-submission eligibility check: one submission per (scope, survey type, year,
		// half-year); reports duplicate/future/past-period rejection (both survey types)
		healthChecks.GET("/health-checks/eligibility", handler.CheckSurveyEligibility)

		// Assessment periods (dynamic dropdown data)
		healthChecks.GET("/assessment-periods", handler.GetAssessmentPeriods)
	}
}
