package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/investigation"
)

type createHypothesisTestRequest struct {
	TestKey string `json:"test_key" binding:"required"`
	TestKind string `json:"test_kind" binding:"required"`
	Proposition string `json:"proposition" binding:"required"`
	ExpectedIfTrue string `json:"expected_if_true"`
	ExpectedIfFalse string `json:"expected_if_false"`
	Method json.RawMessage `json:"method"`
}

type recordHypothesisTestResultRequest struct {
	ResultStatus string `json:"result_status" binding:"required"`
	ResultNote string `json:"result_note" binding:"required"`
}

type attachHypothesisTestEvidenceRequest struct {
	EvidenceID string `json:"evidence_id" binding:"required"`
	RelationType string `json:"relation_type" binding:"required"`
	Rationale string `json:"rationale" binding:"required"`
}

func registerHypothesisTestRoutes(api *gin.RouterGroup, service *investigation.Service) {
	if service == nil || !service.HypothesisTestsEnabled() {
		return
	}

	api.GET("/investigations/:id/hypotheses/:hypothesisID/tests", func(c *gin.Context) {
		items, err := service.ListHypothesisTests(c.Request.Context(), c.Param("id"), c.Param("hypothesisID"))
		if err != nil {
			writeHypothesisTestError(c, err)
			return
		}
		truncated := len(items) > 100
		if truncated {
			items = items[:100]
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, gin.H{
			"items": items,
			"limit": 100,
			"truncated": truncated,
			"semantics": "test outcomes are recorded observations; they do not automatically change hypothesis status or establish business truth",
		})
	})

	api.POST("/investigations/:id/hypotheses/:hypothesisID/tests", func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 32<<10)
		var req createHypothesisTestRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{
				"code": "INVALID_HYPOTHESIS_TEST_REQUEST", "message": "A test key, test kind and proposition are required.",
			}})
			return
		}
		item, err := service.CreateHypothesisTest(c.Request.Context(), c.Param("id"), c.Param("hypothesisID"),
			investigation.CreateHypothesisTestInput{
				RequestID: c.GetString("request_id"),
				TestKey: req.TestKey,
				TestKind: investigation.HypothesisTestKind(req.TestKind),
				Proposition: req.Proposition,
				ExpectedIfTrue: req.ExpectedIfTrue,
				ExpectedIfFalse: req.ExpectedIfFalse,
				Method: req.Method,
			})
		if err != nil {
			writeHypothesisTestError(c, err)
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusCreated, item)
	})

	api.PATCH("/investigations/:id/hypotheses/:hypothesisID/tests/:testID/result", func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 8<<10)
		var req recordHypothesisTestResultRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{
				"code": "INVALID_HYPOTHESIS_TEST_RESULT", "message": "A result status and explanatory note are required.",
			}})
			return
		}
		item, err := service.RecordHypothesisTestResult(c.Request.Context(), c.Param("id"), c.Param("hypothesisID"), c.Param("testID"),
			investigation.RecordHypothesisTestResultInput{
				RequestID: c.GetString("request_id"),
				ResultStatus: investigation.HypothesisTestResultStatus(req.ResultStatus),
				ResultNote: req.ResultNote,
			})
		if err != nil {
			writeHypothesisTestError(c, err)
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, item)
	})

	api.POST("/investigations/:id/hypotheses/:hypothesisID/tests/:testID/evidence", func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 8<<10)
		var req attachHypothesisTestEvidenceRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{
				"code": "INVALID_HYPOTHESIS_TEST_EVIDENCE", "message": "An evidence ID, relation type and rationale are required.",
			}})
			return
		}
		item, err := service.AttachHypothesisTestEvidence(c.Request.Context(), c.Param("id"), c.Param("hypothesisID"), c.Param("testID"),
			investigation.AttachHypothesisTestEvidenceInput{
				RequestID: c.GetString("request_id"),
				EvidenceID: req.EvidenceID,
				RelationType: investigation.HypothesisTestEvidenceRelation(req.RelationType),
				Rationale: req.Rationale,
			})
		if err != nil {
			writeHypothesisTestError(c, err)
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusCreated, item)
	})
}

func writeHypothesisTestError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, investigation.ErrLifecycleUnavailable):
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": gin.H{
			"code": "HYPOTHESIS_TEST_LIFECYCLE_NOT_READY", "message": "The hypothesis test repository is not configured.",
		}})
	case errors.Is(err, investigation.ErrHypothesisNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": gin.H{
			"code": "HYPOTHESIS_NOT_FOUND", "message": "Hypothesis was not found in this investigation.",
		}})
	case errors.Is(err, investigation.ErrHypothesisTestNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": gin.H{
			"code": "HYPOTHESIS_TEST_NOT_FOUND", "message": "Hypothesis test was not found in this investigation.",
		}})
	case errors.Is(err, investigation.ErrHypothesisTestConflict):
		c.JSON(http.StatusConflict, gin.H{"error": gin.H{
			"code": "HYPOTHESIS_TEST_KEY_CONFLICT", "message": "A test with this key already exists for the hypothesis.",
		}})
	case errors.Is(err, investigation.ErrHypothesisTestAlreadyRecorded):
		c.JSON(http.StatusConflict, gin.H{"error": gin.H{
			"code": "HYPOTHESIS_TEST_RESULT_IMMUTABLE", "message": "A test result can be recorded only once; create a new test key for a rerun or correction.",
		}})
	case errors.Is(err, investigation.ErrEvidenceNotActive):
		c.JSON(http.StatusConflict, gin.H{"error": gin.H{
			"code": "HYPOTHESIS_TEST_EVIDENCE_NOT_ACTIVE", "message": "Only ACTIVE evidence can be attached; capture a new evidence record or record the stale item separately.",
		}})
	case errors.Is(err, investigation.ErrEvidenceNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": gin.H{
			"code": "EVIDENCE_NOT_FOUND", "message": "Evidence was not found in this project.",
		}})
	case errors.Is(err, investigation.ErrInvalidInput):
		c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{
			"code": "INVALID_HYPOTHESIS_TEST_INPUT", "message": err.Error(),
		}})
	case errors.Is(err, investigation.ErrInvalidHypothesisTestTransition):
		c.JSON(http.StatusConflict, gin.H{"error": gin.H{
			"code": "INVALID_HYPOTHESIS_TEST_TRANSITION", "message": "A hypothesis test result cannot be changed after it has been recorded.",
		}})
	default:
		writeInvestigationError(c, err)
	}
}
