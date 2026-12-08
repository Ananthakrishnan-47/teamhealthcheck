package v1

import (
	"database/sql"

	"github.com/agopalakrishnan/teams360/backend/application/services"
	"github.com/agopalakrishnan/teams360/backend/domain/team"
	"github.com/agopalakrishnan/teams360/backend/interfaces/middleware"
	"github.com/gin-gonic/gin"
)

// SetupTeamDashboardRoutes registers team lead dashboard routes
// All routes require JWT authentication and lead access: the team's assigned
// lead or someone in its supervisor chain. Membership alone is not enough.
func SetupTeamDashboardRoutes(router *gin.Engine, db *sql.DB, teamRepo team.Repository, jwtService *services.JWTService) {
	handler := NewTeamDashboardHandler(db)

	// Team Lead Dashboard routes - require authentication + lead access
	dashboard := router.Group("/api/v1/teams/:teamId/dashboard")
	dashboard.Use(middleware.JWTAuthMiddleware(jwtService))
	dashboard.Use(middleware.LeadAccessMiddleware("teamId", teamRepo))
	{
		dashboard.GET("/health-summary", handler.GetHealthSummary)
		dashboard.GET("/response-distribution", handler.GetResponseDistribution)
		dashboard.GET("/individual-responses", handler.GetIndividualResponses)
		dashboard.GET("/trends", handler.GetTrends)
	}
}
