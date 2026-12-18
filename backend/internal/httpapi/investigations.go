package httpapi

import (
	"errors"
	"net/http"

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
