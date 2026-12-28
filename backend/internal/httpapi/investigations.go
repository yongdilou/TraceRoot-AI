package httpapi

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/investigation"
)

type createInvestigationRequest struct {
	Title            string                `json:"title" binding:"required"`
	ProblemStatement string                `json:"problem_statement" binding:"required"`
	Anchors          investigation.Anchors `json:"input_anchors"`
	Budget           investigation.Budget  `json:"budget"`
}

func registerInvestigationRoutes(api *gin.RouterGroup, service *investigation.Service) {
	if service == nil {
		return
	}
	api.POST("/projects/:projectID/investigations", func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10)
		var req createInvestigationRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{
				"code": "INVALID_REQUEST", "message": "A valid investigation title and problem statement are required.",
			}})
			return
		}
		created, err := service.Create(c.Request.Context(), investigation.CreateInput{
			RequestID: c.GetString("request_id"),
			ProjectID: c.Param("projectID"),
			Title: req.Title,
			ProblemStatement: req.ProblemStatement,
			Anchors: req.Anchors,
			Budget: req.Budget,
		})
		if err != nil {
			writeInvestigationError(c, err)
			return
		}
		c.JSON(http.StatusCreated, created)
	})

	api.GET("/investigations/:id", func(c *gin.Context) {
		item, err := service.GetByID(c.Request.Context(), c.Param("id"))
		if err != nil {
			writeInvestigationError(c, err)
			return
		}
		c.JSON(http.StatusOK, item)
	})

	api.GET("/investigations/:id/events", func(c *gin.Context) {
		after, err := strconv.ParseInt(c.DefaultQuery("after", "0"), 10, 64)
		if err != nil || after < 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{
				"code": "INVALID_EVENT_CURSOR", "message": "after must be a non-negative event sequence number.",
			}})
			return
		}
		limit := 50
		if raw := c.Query("limit"); raw != "" {
			parsed, parseErr := strconv.Atoi(raw)
			if parseErr != nil || parsed < 1 || parsed > 100 {
				c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{
					"code": "INVALID_EVENT_LIMIT", "message": "limit must be an integer between 1 and 100.",
				}})
				return
			}
			limit = parsed
		}
		page, err := service.ListEvents(c.Request.Context(), c.Param("id"), after, limit)
		if err != nil {
			if errors.Is(err, investigation.ErrEventStoreUnavailable) {
				c.JSON(http.StatusServiceUnavailable, gin.H{"error": gin.H{
					"code": "EVENT_TIMELINE_NOT_READY", "message": "The investigation event store is not configured.",
				}})
				return
			}
			writeInvestigationError(c, err)
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, page)
	})
}

func writeInvestigationError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, investigation.ErrInvalidInput):
		c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{
			"code": "INVALID_INVESTIGATION", "message": err.Error(),
		}})
	case errors.Is(err, investigation.ErrProjectNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": gin.H{
			"code": "PROJECT_NOT_FOUND", "message": "Project was not found.",
		}})
	case errors.Is(err, investigation.ErrNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": gin.H{
			"code": "INVESTIGATION_NOT_FOUND", "message": "Investigation was not found.",
		}})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{
			"code": "INTERNAL_ERROR", "message": "The investigation request could not be completed.",
		}})
	}
}
