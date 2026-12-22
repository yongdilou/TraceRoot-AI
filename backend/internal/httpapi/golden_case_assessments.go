package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/goldenassessment"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/investigation"
)

type recordGoldenCaseAssessmentRequest struct {
	CaseID string `json:"case_id" binding:"required"`
	CheckID string `json:"check_id" binding:"required"`
	Status string `json:"status" binding:"required"`
	Rationale string `json:"rationale" binding:"required"`
	SupersedesAssessmentID string `json:"supersedes_assessment_id"`
	Evidence []goldenassessment.EvidenceLinkInput `json:"evidence"`
}

func registerGoldenCaseAssessmentRoutes(api *gin.RouterGroup, service *goldenassessment.Service) {
	if service == nil || !service.Enabled() { return }

	api.POST("/investigations/:id/golden-case-check-assessments", func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 32<<10)
		var request recordGoldenCaseAssessmentRequest
		if err := c.ShouldBindJSON(&request); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{
				"code": "INVALID_GOLDEN_CASE_ASSESSMENT",
				"message": "case_id, check_id, status and rationale are required.",
			}})
			return
		}
		principal := CurrentPrincipal(c)
		item, err := service.Record(c.Request.Context(), goldenassessment.RecordInput{
			InvestigationID: c.Param("id"),
			CaseID: request.CaseID,
			CheckID: request.CheckID,
			Status: goldenassessment.Status(request.Status),
			Rationale: request.Rationale,
			SupersedesAssessmentID: request.SupersedesAssessmentID,
			ActorSubject: principal.Subject,
			RequestID: c.GetString("request_id"),
			Evidence: request.Evidence,
		})
		if err != nil {
			writeGoldenCaseAssessmentError(c, err)
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusCreated, item)
	})

	api.GET("/investigations/:id/golden-case-check-assessments", func(c *gin.Context) {
		caseID := strings.TrimSpace(c.Query("case_id"))
		if caseID == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{
				"code": "GOLDEN_CASE_ID_REQUIRED", "message": "case_id is required.",
			}})
			return
		}
		items, err := service.ListLatest(c.Request.Context(), c.Param("id"), caseID)
		if err != nil {
			writeGoldenCaseAssessmentError(c, err)
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, gin.H{"items": items, "case_id": caseID})
	})
}

func writeGoldenCaseAssessmentError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, goldenassessment.ErrUnavailable):
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": gin.H{
			"code": "GOLDEN_CASE_ASSESSMENT_NOT_READY", "message": "The case-check assessment store is not configured.",
		}})
	case errors.Is(err, goldenassessment.ErrNotFound), errors.Is(err, investigation.ErrNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": gin.H{
			"code": "GOLDEN_CASE_ASSESSMENT_RESOURCE_NOT_FOUND", "message": "The investigation, case manifest or required check was not found.",
		}})
	case errors.Is(err, goldenassessment.ErrRevisionConflict):
		c.JSON(http.StatusConflict, gin.H{"error": gin.H{
			"code": "GOLDEN_CASE_ASSESSMENT_REVISION_CONFLICT", "message": "A new assessment must supersede the latest recorded revision.",
		}})
	case errors.Is(err, goldenassessment.ErrInvalidInput):
		c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{
			"code": "INVALID_GOLDEN_CASE_ASSESSMENT", "message": err.Error(),
		}})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{
			"code": "GOLDEN_CASE_ASSESSMENT_FAILED", "message": "The case-check assessment could not be recorded or read.",
		}})
	}
}
