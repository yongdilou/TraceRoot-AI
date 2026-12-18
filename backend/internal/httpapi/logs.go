package httpapi

import (
	"context"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/logsearch"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/policy"
)

func registerLogRoutes(api *gin.RouterGroup, service *logsearch.Service) {
	if service == nil {
		return
	}
	api.POST("/logs/search", func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10)
		var input logsearch.SearchInput
		if err := c.ShouldBindJSON(&input); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{
				"code": "INVALID_REQUEST", "message": "A valid bounded log-search request is required.",
			}})
			return
		}
		result, err := service.Search(c.Request.Context(), input)
		if err != nil {
			writeLogSearchError(c, err)
			return
		}
		c.JSON(http.StatusOK, result)
	})
}

func writeLogSearchError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, logsearch.ErrInvalidSearch):
		c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{
			"code": "INVALID_LOG_SEARCH", "message": err.Error(),
		}})
	case errors.Is(err, logsearch.ErrNotReady):
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": gin.H{
			"code": "LOG_SEARCH_NOT_READY", "message": "The log search connector or evidence store is not configured.",
		}})
	case errors.Is(err, policy.ErrForbidden):
		c.JSON(http.StatusForbidden, gin.H{"error": gin.H{
			"code": "QUERY_BLOCKED_BY_POLICY", "message": "The requested source scope or query was blocked by read-only policy.",
		}})
	case errors.Is(err, context.DeadlineExceeded):
		c.JSON(http.StatusGatewayTimeout, gin.H{"error": gin.H{
			"code": "LOG_SOURCE_TIMEOUT", "message": "The log source did not respond within the configured timeout.",
		}})
	default:
		c.JSON(http.StatusBadGateway, gin.H{"error": gin.H{
			"code": "LOG_SOURCE_ERROR", "message": "The log source query could not be completed.",
		}})
	}
}
