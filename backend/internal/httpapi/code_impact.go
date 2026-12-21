package httpapi

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/codeimpact"
)

func registerCodeImpactRoutes(api *gin.RouterGroup, service *codeimpact.Service) {
	if service==nil||!service.Enabled(){return}
	api.GET("/projects/:projectID/deployment-baselines/impact",func(c *gin.Context){
		report,err:=service.Analyze(c.Request.Context(),codeimpact.Input{
			ProjectID:c.Param("projectID"),RepositoryID:c.Query("repository_id"),
			Environment:c.Query("environment"),CandidateCommitSHA:c.Query("candidate_commit_sha"),
		})
		if err!=nil{writeCodeImpactError(c,err);return}
		c.Header("Cache-Control","no-store")
		c.JSON(http.StatusOK,report)
	})
}
func writeCodeImpactError(c *gin.Context,err error){
	switch{
	case errors.Is(err,codeimpact.ErrUnavailable):
		c.JSON(http.StatusServiceUnavailable,gin.H{"error":gin.H{"code":"CODE_IMPACT_NOT_READY","message":"Code impact analysis requires PostgreSQL and a configured local read-only Git mirror."}})
	case errors.Is(err,codeimpact.ErrInvalidInput):
		c.JSON(http.StatusBadRequest,gin.H{"error":gin.H{"code":"INVALID_CODE_IMPACT_INPUT","message":"A valid project UUID, repository UUID, environment and full candidate commit SHA are required."}})
	case errors.Is(err,codeimpact.ErrNotFound):
		c.JSON(http.StatusNotFound,gin.H{"error":gin.H{"code":"CODE_IMPACT_BASELINE_NOT_FOUND","message":"No deployment declaration exists for the selected project, repository and environment."}})
	default:
		c.JSON(http.StatusInternalServerError,gin.H{"error":gin.H{"code":"CODE_IMPACT_FAILED","message":"The bounded read-only code impact analysis could not be completed."}})
	}
}
