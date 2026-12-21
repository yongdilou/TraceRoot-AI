package httpapi

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/auditcorrelation"
)

func registerAuditCorrelationRoutes(api *gin.RouterGroup, service *auditcorrelation.Service) {
	if service == nil || !service.Enabled() {
		return
	}
	api.GET("/projects/:projectID/audit-events", func(c *gin.Context) {
		limit := 50
		offset := 0
		if raw := c.Query("limit"); raw != "" {
			parsed, err := strconv.Atoi(raw)
			if err != nil || parsed < 1 || parsed > 100 {
				c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{
					"code": "INVALID_AUDIT_LIMIT", "message": "limit must be an integer between 1 and 100.",
				}})
				return
			}
			limit = parsed
		}
		if raw := c.Query("offset"); raw != "" {
			parsed, err := strconv.Atoi(raw)
			if err != nil || parsed < 0 || parsed > 100000 {
				c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{
					"code": "INVALID_AUDIT_OFFSET", "message": "offset must be an integer between 0 and 100000.",
				}})
				return
			}
			offset = parsed
		}

		page, err := service.List(
			c.Request.Context(), c.Param("projectID"), c.Query("request_id"), limit, offset,
		)
		if err != nil {
			switch {
			case errors.Is(err, auditcorrelation.ErrInvalidInput):
				c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{
					"code": "INVALID_AUDIT_QUERY",
					"message": "A valid project UUID and exact 1-128 character request_id using [A-Za-z0-9._:-] are required.",
				}})
			case errors.Is(err, auditcorrelation.ErrUnavailable):
				c.JSON(http.StatusServiceUnavailable, gin.H{"error": gin.H{
					"code": "AUDIT_CORRELATION_NOT_READY", "message": "The audit correlation repository is not configured.",
				}})
			default:
				c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{
					"code": "AUDIT_CORRELATION_FAILED", "message": "The audit correlation query could not be completed.",
				}})
			}
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, page)
	})
}
