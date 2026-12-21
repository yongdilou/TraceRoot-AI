package httpapi

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/deploymentbaseline"
)

type createDeploymentBaselineRequest struct {
	RepositoryID string `json:"repository_id" binding:"required"`
	Environment string `json:"environment" binding:"required"`
	DeploymentID string `json:"deployment_id" binding:"required"`
	CommitSHA string `json:"commit_sha" binding:"required"`
	SourceKind string `json:"source_kind" binding:"required"`
	EvidenceID string `json:"evidence_id"`
	AttestationNote string `json:"attestation_note" binding:"required"`
}

func registerDeploymentBaselineRoutes(api *gin.RouterGroup, service *deploymentbaseline.Service) {
	if service == nil || !service.Enabled() { return }

	api.POST("/projects/:projectID/deployment-baselines", func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 8<<10)
		var req createDeploymentBaselineRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{
				"code": "INVALID_DEPLOYMENT_BASELINE_REQUEST",
				"message": "repository_id, environment, deployment_id, commit_sha, source_kind and attestation_note are required.",
			}})
			return
		}
		item, err := service.Create(c.Request.Context(), deploymentbaseline.CreateInput{
			ProjectID: c.Param("projectID"), RepositoryID: req.RepositoryID,
			Environment: req.Environment, DeploymentID: req.DeploymentID,
			CommitSHA: req.CommitSHA, SourceKind: deploymentbaseline.SourceKind(req.SourceKind),
			EvidenceID: req.EvidenceID, AttestationNote: req.AttestationNote,
		})
		if err != nil { writeDeploymentBaselineError(c, err); return }
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusCreated, item)
	})

	api.GET("/projects/:projectID/deployment-baselines", func(c *gin.Context) {
		limit := 50
		offset := 0
		var err error
		if raw := c.Query("limit"); raw != "" {
			limit, err = strconv.Atoi(raw)
			if err != nil || limit < 1 || limit > 100 {
				c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"code":"INVALID_DEPLOYMENT_BASELINE_LIMIT","message":"limit must be between 1 and 100."}})
				return
			}
		}
		if raw := c.Query("offset"); raw != "" {
			offset, err = strconv.Atoi(raw)
			if err != nil || offset < 0 || offset > 100000 {
				c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"code":"INVALID_DEPLOYMENT_BASELINE_OFFSET","message":"offset must be between 0 and 100000."}})
				return
			}
		}
		items, err := service.List(c.Request.Context(), deploymentbaseline.ListFilter{
			ProjectID: c.Param("projectID"), RepositoryID: c.Query("repository_id"),
			Environment: c.Query("environment"), Limit: limit, Offset: offset,
		})
		if err != nil { writeDeploymentBaselineError(c, err); return }
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, gin.H{"items":items,"limit":limit,"offset":offset})
	})

	api.GET("/projects/:projectID/deployment-baselines/compare", func(c *gin.Context) {
		result, err := service.Compare(c.Request.Context(), deploymentbaseline.CompareInput{
			ProjectID: c.Param("projectID"), RepositoryID: c.Query("repository_id"),
			Environment: c.Query("environment"), CommitSHA: c.Query("commit_sha"),
		})
		if err != nil { writeDeploymentBaselineError(c, err); return }
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, result)
	})
}

func writeDeploymentBaselineError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, deploymentbaseline.ErrUnavailable):
		c.JSON(http.StatusServiceUnavailable, gin.H{"error":gin.H{"code":"DEPLOYMENT_BASELINE_NOT_READY","message":"Deployment baseline storage is not configured."}})
	case errors.Is(err, deploymentbaseline.ErrInvalidInput):
		c.JSON(http.StatusBadRequest, gin.H{"error":gin.H{"code":"INVALID_DEPLOYMENT_BASELINE_INPUT","message":"The project, repository, environment, commit SHA or attestation note is invalid."}})
	case errors.Is(err, deploymentbaseline.ErrNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error":gin.H{"code":"DEPLOYMENT_BASELINE_NOT_FOUND","message":"No matching project repository or environment baseline was found."}})
	case errors.Is(err, deploymentbaseline.ErrEvidenceMismatch):
		c.JSON(http.StatusConflict, gin.H{"error":gin.H{"code":"DEPLOYMENT_EVIDENCE_MISMATCH","message":"The selected telemetry evidence does not report the exact same repository, environment, deployment ID and commit SHA."}})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error":gin.H{"code":"DEPLOYMENT_BASELINE_FAILED","message":"The deployment baseline operation could not be completed."}})
	}
}
