package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/authn"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/projectaccess"
)

type principalContextKey struct{}

type ProjectAuthorizer interface {
	GetProjectRole(context.Context, string, string) (string, error)
	ResolveResourceProjectID(context.Context, string, string) (string, error)
}

func CurrentPrincipal(c *gin.Context) authn.Principal {
	value, ok := c.Get("authn_principal")
	if !ok {
		return authn.Principal{}
	}
	principal, _ := value.(authn.Principal)
	return principal
}

// AuthenticationAndAuthorization validates OAuth2 bearer access tokens through
// token introspection, then enforces project membership and role permissions.
func AuthenticationAndAuthorization(
	authenticator authn.Authenticator,
	access ProjectAuthorizer,
	systemAdminSubjects []string,
) gin.HandlerFunc {
	systemAdmins := make(map[string]struct{}, len(systemAdminSubjects))
	for _, subject := range systemAdminSubjects {
		subject = strings.TrimSpace(subject)
		if subject != "" {
			systemAdmins[subject] = struct{}{}
		}
	}

	return func(c *gin.Context) {
		route := c.FullPath()
		if c.Request.Method == http.MethodGet &&
			(route == "/api/v1/meta" || route == "/api/v1/capabilities") {
			c.Next()
			return
		}
		if authenticator == nil {
			c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"error": gin.H{
				"code": "AUTHENTICATION_NOT_CONFIGURED",
				"message": "Protected API access is disabled because authentication is not configured.",
			}})
			return
		}

		token, ok := bearerToken(c.GetHeader("Authorization"))
		if !ok {
			c.Header("WWW-Authenticate", "Bearer")
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": gin.H{
				"code": "UNAUTHENTICATED", "message": "A valid bearer access token is required.",
			}})
			return
		}
		principal, err := authenticator.Authenticate(c.Request.Context(), token)
		if err != nil && !errors.Is(err, authn.ErrUnauthenticated) {
			c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"error": gin.H{
				"code": "AUTHENTICATION_PROVIDER_UNAVAILABLE",
				"message": "The identity provider could not validate the access token. Retry the request.",
			}})
			return
		}
		if errors.Is(err, authn.ErrUnauthenticated) || principal.Subject == "" {
			c.Header("WWW-Authenticate", "Bearer error=\"invalid_token\"")
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": gin.H{
				"code": "UNAUTHENTICATED", "message": "The access token is invalid, inactive, or expired.",
			}})
			return
		}
		c.Set("authn_principal", principal)
		c.Request = c.Request.WithContext(context.WithValue(c.Request.Context(), principalContextKey{}, principal))

		if _, isSystemAdmin := systemAdmins[principal.Subject]; isSystemAdmin {
			c.Set("project_role", "SYSTEM_ADMIN")
			c.Next()
			return
		}
		if route == "/api/v1/projects" && c.Request.Method == http.MethodPost {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": gin.H{
				"code": "SYSTEM_ADMIN_REQUIRED",
				"message": "Creating projects requires a configured system administrator.",
			}})
			return
		}
		if route == "/api/v1/projects" && c.Request.Method == http.MethodGet {
			if access == nil {
				c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"error": gin.H{
					"code": "PROJECT_AUTHORIZATION_NOT_CONFIGURED",
					"message": "Project membership listing is unavailable.",
				}})
				return
			}
			c.Set("project_role", "PROJECT_MEMBER_LIST")
			c.Next()
			return
		}
		if access == nil {
			c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"error": gin.H{
				"code": "PROJECT_AUTHORIZATION_NOT_CONFIGURED",
				"message": "Project access checks are unavailable.",
			}})
			return
		}

		projectID, err := projectIDForRequest(c, access)
		if err != nil {
			switch {
			case errors.Is(err, projectaccess.ErrResourceNotFound):
				c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": gin.H{
					"code": "RESOURCE_NOT_FOUND", "message": "The requested project resource was not found.",
				}})
			case errors.Is(err, projectaccess.ErrMembershipInvalid):
				c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{
					"error": gin.H{"code": "PROJECT_SCOPE_REQUIRED", "message": "A valid project scope is required."},
				})
			default:
				c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{
					"error": gin.H{"code": "PROJECT_AUTHORIZATION_UNAVAILABLE", "message": "Project authorization could not be completed."},
				})
			}
			return
		}
		if projectID == "" {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": gin.H{
				"code": "PROJECT_SCOPE_REQUIRED", "message": "This route has no configured project authorization scope.",
			}})
			return
		}
		role, err := access.GetProjectRole(c.Request.Context(), projectID, principal.Subject)
		if err != nil {
			if errors.Is(err, projectaccess.ErrMembershipNotFound) {
				c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": gin.H{
					"code": "PROJECT_ACCESS_DENIED", "message": "The authenticated subject is not an active member of this project.",
				}})
				return
			}
			c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"error": gin.H{
				"code": "PROJECT_AUTHORIZATION_UNAVAILABLE", "message": "Project authorization could not be completed.",
			}})
			return
		}
		if !roleAllows(role, requiredProjectPermission(c, route)) {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": gin.H{
				"code": "PROJECT_PERMISSION_DENIED", "message": "The project membership role does not permit this operation.",
			}})
			return
		}
		c.Set("project_id", projectID)
		c.Set("project_role", role)
		c.Next()
	}
}

type projectPermission int

const (
	permissionRead projectPermission = iota + 1
	permissionWrite
	permissionIngest
	permissionManageMembers
)

func requiredProjectPermission(c *gin.Context, route string) projectPermission {
	if strings.Contains(route, "/members") || strings.HasSuffix(route, "/audit-events") {
		return permissionManageMembers
	}
	if route == "/api/v1/otel/v1/traces" {
		return permissionIngest
	}
	if c.Request.Method == http.MethodGet || route == "/api/v1/logs/search" {
		return permissionRead
	}
	return permissionWrite
}

func roleAllows(role string, permission projectPermission) bool {
	switch permission {
	case permissionRead:
		return role == "OWNER" || role == "ADMIN" || role == "INVESTIGATOR" || role == "VIEWER"
	case permissionWrite:
		return role == "OWNER" || role == "ADMIN" || role == "INVESTIGATOR"
	case permissionIngest:
		return role == "OWNER" || role == "ADMIN" || role == "INGESTOR"
	case permissionManageMembers:
		return role == "OWNER" || role == "ADMIN"
	default:
		return false
	}
}

func bearerToken(header string) (string, bool) {
	parts := strings.Fields(header)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || parts[1] == "" {
		return "", false
	}
	return parts[1], true
}

func projectIDForRequest(c *gin.Context, access ProjectAuthorizer) (string, error) {
	if id := strings.TrimSpace(c.Param("projectID")); id != "" {
		return id, nil
	}
	path := c.Request.URL.Path
	if strings.HasPrefix(path, "/api/v1/projects/") {
		return strings.TrimSpace(c.Param("id")), nil
	}
	if strings.HasPrefix(path, "/api/v1/repositories/") {
		return access.ResolveResourceProjectID(c.Request.Context(), "repository", c.Param("id"))
	}
	if strings.HasPrefix(path, "/api/v1/investigations/") {
		return access.ResolveResourceProjectID(c.Request.Context(), "investigation", c.Param("id"))
	}
	if strings.HasPrefix(path, "/api/v1/claims/") {
		return access.ResolveResourceProjectID(c.Request.Context(), "claim", c.Param("id"))
	}
	if path == "/api/v1/logs/search" {
		body, err := io.ReadAll(io.LimitReader(c.Request.Body, (1<<20)+1))
		if err != nil || len(body) > 1<<20 {
			return "", projectaccess.ErrMembershipInvalid
		}
		c.Request.Body = io.NopCloser(bytes.NewReader(body))
		var input struct {
			ProjectID string `json:"project_id"`
		}
		if err := json.Unmarshal(body, &input); err != nil {
			return "", projectaccess.ErrMembershipInvalid
		}
		return strings.TrimSpace(input.ProjectID), nil
	}
	if path == "/api/v1/otel/v1/traces" {
		return strings.TrimSpace(c.GetHeader("X-TraceRoot-Project-ID")), nil
	}
	return "", nil
}
