package httpapi

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/evidencelifecycle"
)

type transitionEvidenceLifecycleRequest struct {
	Status string `json:"status" binding:"required"`
	Reason string `json:"reason" binding:"required"`
}

func registerEvidenceLifecycleRoutes(api *gin.RouterGroup, service *evidencelifecycle.Service) {
	if service == nil || !service.Enabled() {
		return
	}
	api.PATCH("/projects/:projectID/evidence/:evidenceID/lifecycle", func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 8<<10)
		var req transitionEvidenceLifecycleRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{
				"code": "INVALID_EVIDENCE_LIFECYCLE_REQUEST", "message": "A target status and reason are required.",
			}})
			return
		}
		event, err := service.Transition(c.Request.Context(), evidencelifecycle.TransitionInput{
			ProjectID: c.Param("projectID"), EvidenceID: c.Param("evidenceID"),
			ToStatus: evidencelifecycle.Status(req.Status), Reason: req.Reason,
			RequestID: c.GetString("request_id"),
		})
		if err != nil {
			writeEvidenceLifecycleError(c, err)
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusCreated, event)
	})

	api.GET("/projects/:projectID/evidence/:evidenceID/lifecycle-events", func(c *gin.Context) {
		after, err := strconv.ParseInt(c.DefaultQuery("after", "0"), 10, 64)
		if err != nil || after < 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{
				"code": "INVALID_EVIDENCE_EVENT_CURSOR", "message": "after must be a non-negative event sequence number.",
			}})
			return
		}
		limit := 50
		if raw := c.Query("limit"); raw != "" {
			parsed, parseErr := strconv.Atoi(raw)
			if parseErr != nil || parsed < 1 || parsed > 100 {
				c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{
					"code": "INVALID_EVIDENCE_EVENT_LIMIT", "message": "limit must be an integer between 1 and 100.",
				}})
				return
			}
			limit = parsed
		}
		page, err := service.ListEvents(c.Request.Context(), c.Param("projectID"), c.Param("evidenceID"), after, limit)
		if err != nil {
			writeEvidenceLifecycleError(c, err)
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, page)
	})
}

func writeEvidenceLifecycleError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, evidencelifecycle.ErrUnavailable):
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": gin.H{
			"code": "EVIDENCE_LIFECYCLE_NOT_READY", "message": "The evidence lifecycle repository is not configured.",
		}})
	case errors.Is(err, evidencelifecycle.ErrNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": gin.H{
			"code": "EVIDENCE_NOT_FOUND", "message": "Evidence was not found in this project.",
		}})
	case errors.Is(err, evidencelifecycle.ErrInvalidTransition):
		c.JSON(http.StatusConflict, gin.H{"error": gin.H{
			"code": "EVIDENCE_LIFECYCLE_CONFLICT", "message": "Only ACTIVE evidence can transition to a terminal non-active lifecycle state.",
		}})
	case errors.Is(err, evidencelifecycle.ErrInvalidInput):
		c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{
			"code": "INVALID_EVIDENCE_LIFECYCLE_INPUT", "message": err.Error(),
		}})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{
			"code": "INTERNAL_ERROR", "message": "The evidence lifecycle request could not be completed.",
		}})
	}
}
