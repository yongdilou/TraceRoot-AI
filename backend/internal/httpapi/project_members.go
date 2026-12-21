package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/projectaccess"
)

type projectMemberRoleRequest struct {
	Role string `json:"role" binding:"required"`
}

func registerProjectMemberRoutes(api *gin.RouterGroup, store projectaccess.Store) {
	if store == nil {
		return
	}
	api.GET("/projects/:projectID/members", func(c *gin.Context) {
		items, err := store.ListProjectMembers(c.Request.Context(), c.Param("projectID"))
		if err != nil {
			writeProjectMembershipError(c, err)
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, gin.H{"items": items})
	})

	api.GET("/projects/:projectID/members/:subject/events", func(c *gin.Context) {
		limit, err := queryInt(c, "limit", 50)
		if err != nil || limit < 1 || limit > 100 {
			c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{
				"code": "INVALID_AUDIT_LIMIT", "message": "limit must be an integer between 1 and 100.",
			}})
			return
		}
		items, err := store.ListProjectMembershipEvents(
			c.Request.Context(), c.Param("projectID"), c.Param("subject"), limit,
		)
		if err != nil {
			writeProjectMembershipError(c, err)
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, gin.H{"items": items, "limit": limit})
	})

	api.PUT("/projects/:projectID/members/:subject", func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 8<<10)
		var req projectMemberRoleRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{
				"code": "INVALID_MEMBERSHIP_REQUEST", "message": "A valid project role is required.",
			}})
			return
		}
		principal := CurrentPrincipal(c)
		item, err := store.UpsertProjectMember(
			c.Request.Context(), c.Param("projectID"), principal.Subject,
			c.Param("subject"), strings.ToUpper(strings.TrimSpace(req.Role)),
			c.GetString("project_role"), c.GetString("request_id"),
		)
		if err != nil {
			writeProjectMembershipError(c, err)
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, item)
	})

	api.DELETE("/projects/:projectID/members/:subject", func(c *gin.Context) {
		principal := CurrentPrincipal(c)
		if err := store.RevokeProjectMember(
			c.Request.Context(), c.Param("projectID"), principal.Subject, c.Param("subject"),
			c.GetString("project_role"), c.GetString("request_id"),
		); err != nil {
			writeProjectMembershipError(c, err)
			return
		}
		c.Status(http.StatusNoContent)
	})
}

func writeProjectMembershipError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, projectaccess.ErrMembershipInvalid):
		c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{
			"code": "INVALID_MEMBERSHIP", "message": "The project membership input is invalid.",
		}})
	case errors.Is(err, projectaccess.ErrMembershipForbidden):
		c.JSON(http.StatusForbidden, gin.H{"error": gin.H{
			"code": "MEMBERSHIP_OPERATION_FORBIDDEN", "message": "The actor cannot grant or revoke this membership.",
		}})
	case errors.Is(err, projectaccess.ErrMembershipNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": gin.H{
			"code": "MEMBERSHIP_NOT_FOUND", "message": "The active membership was not found.",
		}})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{
			"code": "INTERNAL_ERROR", "message": "The membership request could not be completed.",
		}})
	}
}
