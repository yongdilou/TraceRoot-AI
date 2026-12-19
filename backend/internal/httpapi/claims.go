package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	claimapp "github.com/yongdilou/TraceRoot-AI/backend/internal/claim"
)

type createClaimRequest struct {
	Key        string `json:"claim_key" binding:"required"`
	Type       string `json:"claim_type" binding:"required"`
	Statement  string `json:"statement" binding:"required"`
	Scope      json.RawMessage `json:"scope"`
	Conditions json.RawMessage `json:"conditions"`
}

type createClaimRevisionRequest struct {
	Type         string          `json:"claim_type"`
	Statement    string          `json:"statement"`
	Scope        json.RawMessage `json:"scope"`
	Conditions   json.RawMessage `json:"conditions"`
	ChangeReason string          `json:"change_reason" binding:"required"`
}

type attachClaimEvidenceRequest struct {
	EvidenceID   string `json:"evidence_id" binding:"required"`
	RelationType string `json:"relation_type" binding:"required"`
	Rationale    string `json:"rationale"`
}

type updateClaimEpistemicStatusRequest struct {
	Status string `json:"epistemic_status" binding:"required"`
}

type createConflictRequest struct {
	Type         string `json:"conflict_type" binding:"required"`
	LeftClaimID  string `json:"left_claim_id" binding:"required"`
	RightClaimID string `json:"right_claim_id" binding:"required"`
	Description  string `json:"description" binding:"required"`
}

func registerClaimRoutes(api *gin.RouterGroup, service *claimapp.Service) {
	if service == nil || !service.Enabled() {
		return
	}

	api.POST("/projects/:projectID/claims", func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 96<<10)
		var req createClaimRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{
				"code": "INVALID_CLAIM_REQUEST", "message": "A claim key, type and statement are required.",
			}})
			return
		}
		item, err := service.Create(c.Request.Context(), claimapp.CreateInput{
			RequestID: c.GetString("request_id"), ProjectID: c.Param("projectID"),
			Key: req.Key, Type: claimapp.ClaimType(req.Type), Statement: req.Statement,
			Scope: req.Scope, Conditions: req.Conditions,
		})
		if err != nil {
			writeClaimError(c, err)
			return
		}
		c.JSON(http.StatusCreated, item)
	})

	api.GET("/projects/:projectID/claims", func(c *gin.Context) {
		limit, offset, ok := parsePage(c)
		if !ok {
			c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{
				"code": "INVALID_PAGE", "message": "limit must be 1-100 and offset must be a non-negative integer.",
			}})
			return
		}
		items, err := service.List(c.Request.Context(), c.Param("projectID"), limit, offset)
		if err != nil {
			writeClaimError(c, err)
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, gin.H{"items": items, "limit": limit, "offset": offset})
	})

	api.GET("/claims/:id", func(c *gin.Context) {
		item, err := service.GetByID(c.Request.Context(), c.Param("id"))
		if err != nil {
			writeClaimError(c, err)
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, item)
	})

	api.POST("/claims/:id/revisions", func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 96<<10)
		var req createClaimRevisionRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{
				"code": "INVALID_CLAIM_REVISION_REQUEST", "message": "A change reason is required for a new Claim revision.",
			}})
			return
		}
		item, err := service.CreateRevision(c.Request.Context(), c.Param("id"), claimapp.RevisionInput{
			RequestID: c.GetString("request_id"), Type: claimapp.ClaimType(req.Type),
			Statement: req.Statement, Scope: req.Scope, Conditions: req.Conditions,
			ChangeReason: req.ChangeReason,
		})
		if err != nil {
			writeClaimError(c, err)
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusCreated, item)
	})

	api.POST("/claims/:id/evidence", func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16<<10)
		var req attachClaimEvidenceRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{
				"code": "INVALID_CLAIM_EVIDENCE_REQUEST", "message": "An evidence ID and typed relation are required.",
			}})
			return
		}
		item, err := service.AttachEvidence(c.Request.Context(), c.Param("id"), claimapp.AttachEvidenceInput{
			RequestID: c.GetString("request_id"), EvidenceID: req.EvidenceID,
			RelationType: claimapp.EvidenceRelation(req.RelationType), Rationale: req.Rationale,
		})
		if err != nil {
			writeClaimError(c, err)
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusCreated, item)
	})

	api.PATCH("/claims/:id/epistemic-status", func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 8<<10)
		var req updateClaimEpistemicStatusRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{
				"code": "INVALID_CLAIM_STATUS_REQUEST", "message": "An epistemic status is required.",
			}})
			return
		}
		item, err := service.SetEpistemicStatus(c.Request.Context(), c.Param("id"), req.Status, c.GetString("request_id"))
		if err != nil {
			writeClaimError(c, err)
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, item)
	})

	api.GET("/claims/:id/events", func(c *gin.Context) {
		after, err := strconv.ParseInt(c.DefaultQuery("after", "0"), 10, 64)
		if err != nil || after < 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{
				"code": "INVALID_CLAIM_EVENT_CURSOR", "message": "after must be a non-negative event sequence number.",
			}})
			return
		}
		limit := 50
		if raw := c.Query("limit"); raw != "" {
			parsed, parseErr := strconv.Atoi(raw)
			if parseErr != nil || parsed < 1 || parsed > 100 {
				c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{
					"code": "INVALID_CLAIM_EVENT_LIMIT", "message": "limit must be an integer between 1 and 100.",
				}})
				return
			}
			limit = parsed
		}
		page, err := service.ListEvents(c.Request.Context(), c.Param("id"), after, limit)
		if err != nil {
			writeClaimError(c, err)
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, page)
	})

	api.POST("/projects/:projectID/conflicts", func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16<<10)
		var req createConflictRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{
				"code": "INVALID_CONFLICT_REQUEST", "message": "A conflict type, two claim IDs and description are required.",
			}})
			return
		}
		item, err := service.CreateConflict(c.Request.Context(), claimapp.CreateConflictInput{
			RequestID: c.GetString("request_id"), ProjectID: c.Param("projectID"),
			Type: req.Type, LeftClaimID: req.LeftClaimID, RightClaimID: req.RightClaimID,
			Description: req.Description,
		})
		if err != nil {
			writeClaimError(c, err)
			return
		}
		c.JSON(http.StatusCreated, item)
	})

	api.GET("/projects/:projectID/conflicts", func(c *gin.Context) {
		limit, offset, ok := parsePage(c)
		if !ok {
			c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{
				"code": "INVALID_PAGE", "message": "limit must be 1-100 and offset must be a non-negative integer.",
			}})
			return
		}
		items, err := service.ListConflicts(c.Request.Context(), c.Param("projectID"), limit, offset)
		if err != nil {
			writeClaimError(c, err)
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, gin.H{"items": items, "limit": limit, "offset": offset})
	})
}

func parsePage(c *gin.Context) (int, int, bool) {
	limit := 50
	offset := 0
	if raw := c.Query("limit"); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 1 || value > 100 { return 0, 0, false }
		limit = value
	}
	if raw := c.Query("offset"); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 0 || value > 100000 { return 0, 0, false }
		offset = value
	}
	return limit, offset, true
}

func writeClaimError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, claimapp.ErrUnavailable):
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": gin.H{"code": "CLAIM_STORE_NOT_READY", "message": "The Claim repository is not configured."}})
	case errors.Is(err, claimapp.ErrNotFound), errors.Is(err, claimapp.ErrEvidenceNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": gin.H{"code": "CLAIM_RESOURCE_NOT_FOUND", "message": "The requested Claim, evidence or conflict resource was not found in this project."}})
	case errors.Is(err, claimapp.ErrEvidenceInactive):
		c.JSON(http.StatusConflict, gin.H{"error": gin.H{"code": "CLAIM_EVIDENCE_INACTIVE", "message": "Only ACTIVE evidence can be newly linked to a Claim. Capture a new evidence record to replace an inactive source."}})
	case errors.Is(err, claimapp.ErrAlreadySuperseded):
		c.JSON(http.StatusConflict, gin.H{"error": gin.H{"code": "CLAIM_ALREADY_SUPERSEDED", "message": "This Claim already has a successor revision; create the next revision from the latest version."}})
	case errors.Is(err, claimapp.ErrNoRevisionChanges):
		c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"code": "CLAIM_REVISION_EMPTY", "message": "A revision must change at least one Claim field."}})
	case errors.Is(err, claimapp.ErrKeyConflict):
		c.JSON(http.StatusConflict, gin.H{"error": gin.H{"code": "CLAIM_KEY_CONFLICT", "message": "A Claim with this key already exists in the project."}})
	case errors.Is(err, claimapp.ErrInsufficientEvidence):
		c.JSON(http.StatusConflict, gin.H{"error": gin.H{"code": "CLAIM_EVIDENCE_REQUIRED", "message": "The requested epistemic status requires active, directionally relevant evidence."}})
	case errors.Is(err, claimapp.ErrConflictingEvidence):
		c.JSON(http.StatusConflict, gin.H{"error": gin.H{"code": "CLAIM_EVIDENCE_CONFLICT", "message": "Active evidence does not support the requested epistemic status consistently."}})
	case errors.Is(err, claimapp.ErrInvalidTransition):
		c.JSON(http.StatusConflict, gin.H{"error": gin.H{"code": "INVALID_CLAIM_STATUS_TRANSITION", "message": "The epistemic status transition is not permitted."}})
	case errors.Is(err, claimapp.ErrInvalidInput):
		c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"code": "INVALID_CLAIM_INPUT", "message": err.Error()}})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"code": "INTERNAL_ERROR", "message": "The Claim request could not be completed."}})
	}
}
