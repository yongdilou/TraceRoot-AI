package httpapi

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/reconciliation"
)

func registerReconciliationRoutes(api *gin.RouterGroup, service *reconciliation.Service) {
	if service == nil || !service.Enabled() { return }
	api.GET("/projects/:projectID/reconciliation", func(c *gin.Context) {
		limit := 100
		if raw := c.Query("limit"); raw != "" {
			parsed, err := strconv.Atoi(raw)
			if err != nil || parsed < 1 || parsed > 200 {
				c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{
					"code": "INVALID_RECONCILIATION_LIMIT",
					"message": "limit must be an integer between 1 and 200.",
				}})
				return
			}
			limit = parsed
		}
		report, err := service.Preview(c.Request.Context(), c.Param("projectID"), limit)
		if err != nil {
			switch err {
			case reconciliation.ErrUnavailable:
				c.JSON(http.StatusServiceUnavailable, gin.H{"error": gin.H{
					"code": "RECONCILIATION_NOT_READY",
					"message": "Knowledge reconciliation storage is not configured.",
				}})
			case reconciliation.ErrInvalidInput:
				c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{
					"code": "INVALID_RECONCILIATION_INPUT",
					"message": "A valid project UUID and limit between 1 and 200 are required.",
				}})
			default:
				c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{
					"code": "RECONCILIATION_PREVIEW_FAILED",
					"message": "The read-only revalidation preview could not be generated.",
				}})
			}
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, report)
	})
}
