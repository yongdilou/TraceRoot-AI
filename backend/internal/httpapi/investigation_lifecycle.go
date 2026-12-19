package httpapi

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/investigation"
)

type createHypothesisRequest struct {
	Statement               string   `json:"statement" binding:"required"`
	ExpectedIfTrue          string   `json:"expected_if_true"`
	ExpectedIfFalse         string   `json:"expected_if_false"`
	FalsificationConditions []string `json:"falsification_conditions"`
	AlternativeExplanations []string `json:"alternative_explanations"`
}

type attachHypothesisEvidenceRequest struct {
	EvidenceID   string `json:"evidence_id" binding:"required"`
	RelationType string `json:"relation_type" binding:"required"`
	Rationale    string `json:"rationale"`
}

type updateHypothesisStatusRequest struct {
	Status string `json:"status" binding:"required"`
}

func registerInvestigationLifecycleRoutes(api *gin.RouterGroup, service *investigation.Service) {
	if service == nil || !service.LifecycleEnabled() {
		return
	}
	api.GET("/investigations/:id/hypotheses", func(c *gin.Context) {
		items, err := service.ListHypotheses(c.Request.Context(), c.Param("id"))
		if err != nil {
			writeInvestigationLifecycleError(c, err)
			return
		}
		truncated := len(items) > 100
		if truncated { items = items[:100] }
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, gin.H{
			"items": items, "limit": 100, "truncated": truncated,
			"semantics": "hypothesis assessments are evidence-linked investigative state, not proof of business truth",
		})
	})
	api.POST("/investigations/:id/hypotheses", func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10)
		var req createHypothesisRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{
				"code": "INVALID_HYPOTHESIS_REQUEST", "message": "A valid hypothesis statement is required.",
			}})
			return
		}
		item, err := service.CreateHypothesis(c.Request.Context(), c.Param("id"), investigation.CreateHypothesisInput{
			RequestID: c.GetString("request_id"), Statement: req.Statement,
			ExpectedIfTrue: req.ExpectedIfTrue, ExpectedIfFalse: req.ExpectedIfFalse,
			FalsificationConditions: req.FalsificationConditions,
			AlternativeExplanations: req.AlternativeExplanations,
		})
		if err != nil {
			writeInvestigationLifecycleError(c, err)
			return
		}
		c.JSON(http.StatusCreated, item)
	})
	api.POST("/investigations/:id/hypotheses/:hypothesisID/evidence", func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16<<10)
		var req attachHypothesisEvidenceRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{
				"code": "INVALID_EVIDENCE_LINK_REQUEST", "message": "A valid evidence ID and relation type are required.",
			}})
			return
		}
		item, err := service.AttachHypothesisEvidence(c.Request.Context(), c.Param("id"), c.Param("hypothesisID"), investigation.AttachEvidenceInput{
			RequestID: c.GetString("request_id"), EvidenceID: req.EvidenceID,
			RelationType: investigation.EvidenceRelation(req.RelationType), Rationale: req.Rationale,
		})
		if err != nil {
			writeInvestigationLifecycleError(c, err)
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, item)
	})
	api.PATCH("/investigations/:id/hypotheses/:hypothesisID/status", func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 8<<10)
		var req updateHypothesisStatusRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{
				"code": "INVALID_HYPOTHESIS_STATUS_REQUEST", "message": "A hypothesis status is required.",
			}})
			return
		}
		item, err := service.UpdateHypothesisStatus(c.Request.Context(), c.Param("id"), c.Param("hypothesisID"), req.Status, c.GetString("request_id"))
		if err != nil {
			writeInvestigationLifecycleError(c, err)
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, item)
	})
}

func writeInvestigationLifecycleError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, investigation.ErrLifecycleUnavailable):
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": gin.H{
			"code": "INVESTIGATION_LIFECYCLE_NOT_READY", "message": "The hypothesis lifecycle repository is not configured.",
		}})
	case errors.Is(err, investigation.ErrInsufficientEvidence):
		c.JSON(http.StatusConflict, gin.H{"error": gin.H{
			"code": "HYPOTHESIS_EVIDENCE_REQUIRED", "message": "A decisive status requires active evidence with a matching typed relation.",
		}})
	case errors.Is(err, investigation.ErrConflictingEvidence):
		c.JSON(http.StatusConflict, gin.H{"error": gin.H{
			"code": "HYPOTHESIS_EVIDENCE_CONFLICT", "message": "Active evidence supports and contradicts this hypothesis; keep it under investigation or inconclusive.",
		}})
	case errors.Is(err, investigation.ErrInvalidTransition):
		c.JSON(http.StatusConflict, gin.H{
			"error": gin.H{"code": "INVALID_HYPOTHESIS_TRANSITION", "message": "The requested hypothesis status transition is not permitted."},
		})
	case errors.Is(err, investigation.ErrHypothesisNotFound):
		c.JSON(http.StatusNotFound, gin.H{
			"error": gin.H{"code": "HYPOTHESIS_NOT_FOUND", "message": "Hypothesis was not found in this investigation."},
		})
	case errors.Is(err, investigation.ErrEvidenceNotFound):
		c.JSON(http.StatusNotFound, gin.H{
			"error": gin.H{"code": "EVIDENCE_NOT_FOUND", "message": "Evidence was not found in this project."},
		})
	case errors.Is(err, investigation.ErrInvalidInput):
		c.JSON(http.StatusBadRequest, gin.H{
			"error": gin.H{"code": "INVALID_HYPOTHESIS_INPUT", "message": err.Error()},
		})
	default:
		writeInvestigationError(c, err)
	}
}
