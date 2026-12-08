package middleware

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"strings"

	"github.com/agopalakrishnan/teams360/backend/application/services"
	"github.com/agopalakrishnan/teams360/backend/interfaces/dto"
	"github.com/agopalakrishnan/teams360/backend/pkg/logger"
	"github.com/gin-gonic/gin"
)

// JWTAuthMiddleware creates a middleware that validates JWT tokens
func JWTAuthMiddleware(jwtService *services.JWTService) gin.HandlerFunc {
	return func(c *gin.Context) {
		log := logger.Get()
		clientIP := c.ClientIP()
		requestID := c.GetString("request_id")
		endpoint := c.Request.URL.Path

		// Get Authorization header
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" {
			log.Auth("token_validation").
				IP(clientIP).
				RequestID(requestID).
				Endpoint(endpoint).
				Reason("missing_authorization_header").
				Details("Request to protected endpoint lacks Authorization header").
				Failure()
			dto.RespondError(c, http.StatusUnauthorized, "Authorization header is required")
			c.Abort()
			return
		}

		// Check Bearer prefix
		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) != 2 || strings.ToLower(parts[0]) != "bearer" {
			log.Auth("token_validation").
				IP(clientIP).
				RequestID(requestID).
				Endpoint(endpoint).
				Reason("invalid_authorization_format").
				Details("Authorization header must use 'Bearer <token>' format").
				Failure()
			dto.RespondError(c, http.StatusUnauthorized, "Authorization header must be Bearer token")
			c.Abort()
			return
		}

		tokenString := parts[1]

		// Validate token
		claims, err := jwtService.ValidateAccessToken(tokenString)
		if err != nil {
			var reason, details string
			switch err {
			case services.ErrExpiredToken:
				reason = "access_token_expired"
				details = "JWT access token has expired, client should use refresh token to obtain new access token"
				dto.RespondError(c, http.StatusUnauthorized, "Token has expired")
			case services.ErrInvalidToken:
				reason = "access_token_invalid"
				details = "JWT access token is malformed, tampered with, or signed with wrong key"
				dto.RespondError(c, http.StatusUnauthorized, "Invalid token")
			default:
				reason = "token_validation_error"
				details = "Unexpected error during token validation: " + err.Error()
				dto.RespondError(c, http.StatusUnauthorized, "Authentication failed")
			}
			log.Auth("token_validation").
				IP(clientIP).
				RequestID(requestID).
				Endpoint(endpoint).
				Reason(reason).
				Details(details).
				Failure()
			c.Abort()
			return
		}

		// Store user info in context for downstream handlers
		c.Set("userID", claims.UserID)
		c.Set("username", claims.Username)
		c.Set("email", claims.Email)
		c.Set("hierarchyLevel", claims.HierarchyLevel)
		c.Set("teamIDs", claims.TeamIDs)
		c.Set("claims", claims)

		c.Next()
	}
}

// OptionalJWTAuthMiddleware validates JWT if present but doesn't require it
func OptionalJWTAuthMiddleware(jwtService *services.JWTService) gin.HandlerFunc {
	return func(c *gin.Context) {
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" {
			c.Next()
			return
		}

		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) != 2 || strings.ToLower(parts[0]) != "bearer" {
			c.Next()
			return
		}

		tokenString := parts[1]
		claims, err := jwtService.ValidateAccessToken(tokenString)
		if err != nil {
			c.Next()
			return
		}

		// Store user info in context
		c.Set("userID", claims.UserID)
		c.Set("username", claims.Username)
		c.Set("email", claims.Email)
		c.Set("hierarchyLevel", claims.HierarchyLevel)
		c.Set("teamIDs", claims.TeamIDs)
		c.Set("claims", claims)

		c.Next()
	}
}

// GetUserIDFromContext extracts user ID from gin context
func GetUserIDFromContext(c *gin.Context) (string, bool) {
	userID, exists := c.Get("userID")
	if !exists {
		return "", false
	}
	return userID.(string), true
}

// GetClaimsFromContext extracts JWT claims from gin context
func GetClaimsFromContext(c *gin.Context) (*services.TokenClaims, bool) {
	claims, exists := c.Get("claims")
	if !exists {
		return nil, false
	}
	return claims.(*services.TokenClaims), true
}

// AdminOnlyMiddleware ensures only admin users (level-1) can access the route
// Must be used AFTER JWTAuthMiddleware
func AdminOnlyMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		log := logger.Get()
		clientIP := c.ClientIP()
		requestID := c.GetString("request_id")
		endpoint := c.Request.URL.Path

		hierarchyLevel, exists := c.Get("hierarchyLevel")
		if !exists {
			log.Auth("authorization").
				IP(clientIP).
				RequestID(requestID).
				Endpoint(endpoint).
				Reason("missing_hierarchy_level").
				Details("User hierarchy level not found in context - ensure JWTAuthMiddleware runs first").
				Failure()
			dto.RespondError(c, http.StatusForbidden, "Access denied: unable to determine user role")
			c.Abort()
			return
		}

		// Admin is level-1 or level-admin (special admin account)
		level := hierarchyLevel.(string)
		if level != "level-1" && level != "level-admin" {
			userID, _ := c.Get("userID")
			log.Auth("authorization").
				UserID(userID.(string)).
				IP(clientIP).
				RequestID(requestID).
				Endpoint(endpoint).
				Reason("insufficient_privileges").
				Details("User attempted to access admin-only endpoint without admin privileges").
				Failure()
			dto.RespondError(c, http.StatusForbidden, "Access denied: admin privileges required")
			c.Abort()
			return
		}

		c.Next()
	}
}

// ManagerOrAboveMiddleware ensures only manager level users (level-3 or above) can access the route
// Hierarchy levels: level-1 (VP/Admin), level-2 (Director), level-3 (Manager)
// Must be used AFTER JWTAuthMiddleware
func ManagerOrAboveMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		log := logger.Get()
		clientIP := c.ClientIP()
		requestID := c.GetString("request_id")
		endpoint := c.Request.URL.Path

		hierarchyLevel, exists := c.Get("hierarchyLevel")
		if !exists {
			log.Auth("authorization").
				IP(clientIP).
				RequestID(requestID).
				Endpoint(endpoint).
				Reason("missing_hierarchy_level").
				Details("User hierarchy level not found in context - ensure JWTAuthMiddleware runs first").
				Failure()
			dto.RespondError(c, http.StatusForbidden, "Access denied: unable to determine user role")
			c.Abort()
			return
		}

		level := hierarchyLevel.(string)
		// Manager or above: level-1 (VP/Admin), level-2 (Director), level-3 (Manager), level-admin (System Admin)
		allowedLevels := map[string]bool{
			"level-1":     true, // VP/Admin
			"level-2":     true, // Director
			"level-3":     true, // Manager
			"level-admin": true, // System Admin
		}

		if !allowedLevels[level] {
			userID, _ := c.Get("userID")
			log.Auth("authorization").
				UserID(userID.(string)).
				IP(clientIP).
				RequestID(requestID).
				Endpoint(endpoint).
				Reason("insufficient_privileges").
				Details("User attempted to access manager endpoint without manager or above privileges").
				Failure()
			dto.RespondError(c, http.StatusForbidden, "Access denied: manager or above privileges required")
			c.Abort()
			return
		}

		c.Next()
	}
}

// TeamAccessChecker answers team-scoped access questions from the database.
// team.Repository implements it; the rules live in its SQL, not here.
type TeamAccessChecker interface {
	CanReadMemberData(ctx context.Context, teamID, userID string) (bool, error)
	CanReadLeadData(ctx context.Context, teamID, userID string) (bool, error)
}

// TeamMembershipMiddleware guards member-level team data (team info, action
// items). The caller must be an active member, the assigned lead, or in the
// team's supervisor chain, checked in the database on every request: the JWT's
// teamIds claim is a login-time snapshot that goes stale after an org sync.
// System admins (level-admin) can access any team.
// Must be used AFTER JWTAuthMiddleware.
func TeamMembershipMiddleware(paramName string, checker TeamAccessChecker) gin.HandlerFunc {
	return teamAccessMiddleware(paramName, checker.CanReadMemberData,
		"User is not an active member, lead or supervisor of the team",
		"Access denied: you do not have access to this team")
}

// LeadAccessMiddleware guards lead-only team data (the Team Lead dashboard and
// every member's sessions). Only the team's assigned lead and the people in its
// supervisor chain pass; ordinary members, whatever their global role, do not.
// System admins (level-admin) can access any team.
// Must be used AFTER JWTAuthMiddleware.
func LeadAccessMiddleware(paramName string, checker TeamAccessChecker) gin.HandlerFunc {
	return teamAccessMiddleware(paramName, checker.CanReadLeadData,
		"User is neither the team's lead nor in its supervisor chain",
		"Access denied: only this team's lead and their reporting chain can view this")
}

func teamAccessMiddleware(
	paramName string,
	allowed func(ctx context.Context, teamID, userID string) (bool, error),
	denyDetails, denyMessage string,
) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID, ok := c.Get("userID")
		uid, isString := userID.(string)
		if !ok || !isString {
			dto.RespondError(c, http.StatusForbidden, "Access denied: user not authenticated")
			c.Abort()
			return
		}

		targetTeamID := c.Param(paramName)
		if targetTeamID == "" {
			c.Next() // No team specified, let handler deal with it
			return
		}

		if level, _ := c.Get("hierarchyLevel"); level == "level-admin" {
			c.Next()
			return
		}

		ok, err := allowed(c.Request.Context(), targetTeamID, uid)
		if err != nil {
			logger.Get().Error("team access check failed: " + err.Error())
			dto.RespondError(c, http.StatusInternalServerError, "Failed to verify team access")
			c.Abort()
			return
		}
		if !ok {
			logger.Get().Auth("authorization").
				UserID(uid).
				IP(c.ClientIP()).
				RequestID(c.GetString("request_id")).
				Endpoint(c.Request.URL.Path).
				Reason("team_access_denied").
				Details(denyDetails).
				Failure()
			dto.RespondError(c, http.StatusForbidden, denyMessage)
			c.Abort()
			return
		}

		c.Next()
	}
}

// SubordinateOrSelfMiddleware limits /managers/:managerId/... routes to the
// caller's own data, or, for directors and VPs, to people below them in the
// reports_to tree. Without this, any director or VP could open any other
// manager's pods by changing the ID in the URL. System admins can open anyone.
// Must be used AFTER JWTAuthMiddleware.
func SubordinateOrSelfMiddleware(paramName string, db *sql.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID, _ := c.Get("userID")
		level, _ := c.Get("hierarchyLevel")
		target := c.Param(paramName)

		if uid, ok := userID.(string); ok && uid == target {
			c.Next()
			return
		}
		if level == "level-admin" {
			c.Next()
			return
		}
		if level == "level-1" || level == "level-2" {
			var below bool
			err := db.QueryRowContext(c.Request.Context(), `
				WITH RECURSIVE below AS (
					SELECT id FROM users WHERE reports_to = $1
					UNION
					SELECT u.id FROM users u JOIN below b ON u.reports_to = b.id
				)
				SELECT EXISTS(SELECT 1 FROM below WHERE id = $2)`, userID, target).Scan(&below)
			if err != nil {
				logger.Get().Error("subordinate check failed: " + err.Error())
				dto.RespondError(c, http.StatusInternalServerError, "Failed to verify access")
				c.Abort()
				return
			}
			if below {
				c.Next()
				return
			}
		}

		logger.Get().Auth("authorization").
			UserID(fmt.Sprint(userID)).
			IP(c.ClientIP()).
			RequestID(c.GetString("request_id")).
			Endpoint(c.Request.URL.Path).
			Reason("access_denied_not_subordinate").
			Details("User requested manager data for someone outside their reporting tree").
			Failure()
		dto.RespondError(c, http.StatusForbidden, "Access denied: user is not in your reporting tree")
		c.Abort()
	}
}
