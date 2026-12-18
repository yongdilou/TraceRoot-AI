package httpapi

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/investigation"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/investigationrunner"
)

func registerInvestigationRunRoutes(api *gin.RouterGroup, service *investigationrunner.Service) {
	if service == nil || !service.Enabled() {
		return
	}
	api.POST("/investigations/:id/run", func(c *gin.Context) {
		result, err := service.Run(c.Request.Context(), c.Param("id"), c.GetString("request_id"))
		if err != nil {
			writeInvestigationRunError(c, err)
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, result)
	})
	api.GET("/investigations/:id/steps", func(c *gin.Context) {
		limit := 50
		if raw := c.Query("limit"); raw != "" {
			parsed, parseErr := strconv.Atoi(raw)
			if parseErr != nil || parsed < 1 || parsed > 100 {
				c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{
					"code": "INVALID_STEP_LIMIT", "message": "limit must be an integer between 1 and 100.",
				}})
				return
			}
			limit = parsed
		}
		items, err := service.ListSteps(c.Request.Context(), c.Param("id"), c.Query("run_id"), limit)
		if err != nil {
			writeInvestigationRunError(c, err)
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, gin.H{"items": items, "limit": limit})
	})
}

func writeInvestigationRunError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, investigationrunner.ErrUnavailable):
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": gin.H{
			"code": "INVESTIGATION_RUN_NOT_READY", "message": "The bounded evidence collection runner is not configured.",
		}})
	case errors.Is(err, investigationrunner.ErrInvalidInput):
		c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{
			"code": "INVALID_INVESTIGATION_RUN", "message": err.Error(),
		}})
	case errors.Is(err, investigation.ErrNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": gin.H{
			"code": "INVESTIGATION_NOT_FOUND", "message": "Investigation was not found.",
		}})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{
			"code": "INVESTIGATION_RUN_FAILED", "message": "The bounded evidence collection run could not be completed.",
		}})
	}
}
