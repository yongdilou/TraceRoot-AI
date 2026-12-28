package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/repository"
)

type createRepositoryRequest struct {
	Name          string `json:"name" binding:"required"`
	RemoteURL     string `json:"remote_url" binding:"required"`
	DefaultBranch string `json:"default_branch"`
}

func registerRepositoryRoutes(api *gin.RouterGroup, service *repository.Service) {
	if service == nil {
		return
	}
	api.POST("/projects/:projectID/repositories", func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 32<<10)
		var req createRepositoryRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{
				"code": "INVALID_REQUEST", "message": "A valid JSON body with name and remote_url is required.",
			}})
			return
		}
		created, err := service.Create(c.Request.Context(), repository.CreateInput{
			ProjectID: c.Param("projectID"),
			Name: strings.TrimSpace(req.Name),
			RemoteURL: req.RemoteURL,
			DefaultBranch: req.DefaultBranch,
		})
		if err != nil {
			writeRepositoryError(c, err)
			return
		}
		c.JSON(http.StatusCreated, created)
	})

	api.GET("/projects/:projectID/repositories", func(c *gin.Context) {
		limit, err := queryInt(c, "limit", 50)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"code": "INVALID_LIMIT", "message": "limit must be an integer between 1 and 100"}})
			return
		}
		offset, err := queryInt(c, "offset", 0)
		if err != nil || offset < 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"code": "INVALID_OFFSET", "message": "offset must be a non-negative integer"}})
			return
		}
		items, err := service.ListByProject(c.Request.Context(), c.Param("projectID"), limit, offset)
		if err != nil {
			writeRepositoryError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"items": items, "limit": limit, "offset": offset})
	})

	api.GET("/repositories/:id", func(c *gin.Context) {
		item, err := service.GetByID(c.Request.Context(), c.Param("id"))
		if err != nil {
			writeRepositoryError(c, err)
			return
		}
		c.JSON(http.StatusOK, item)
	})
}

func writeRepositoryError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, repository.ErrInvalid):
		c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"code": "INVALID_REPOSITORY", "message": err.Error()}})
	case errors.Is(err, repository.ErrConflict):
		c.JSON(http.StatusConflict, gin.H{"error": gin.H{"code": "REPOSITORY_CONFLICT", "message": "A repository with this name or remote already exists in the project."}})
	case errors.Is(err, repository.ErrProjectNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": gin.H{"code": "PROJECT_NOT_FOUND", "message": "Project was not found."}})
	case errors.Is(err, repository.ErrNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": gin.H{"code": "REPOSITORY_NOT_FOUND", "message": "Repository was not found."}})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"code": "INTERNAL_ERROR", "message": "The repository request could not be completed."}})
	}
}
