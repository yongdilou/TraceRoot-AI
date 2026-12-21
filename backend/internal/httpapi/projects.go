package httpapi

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/project"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/projectaccess"
)

type createProjectRequest struct {
	Key         string `json:"key" binding:"required"`
	Name        string `json:"name" binding:"required"`
	Description string `json:"description"`
}

func registerProjectRoutes(api *gin.RouterGroup, service *project.Service, access projectaccess.Store) {
	if service == nil {
		return
	}
	api.POST("/projects", func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
		var req createProjectRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"code": "INVALID_REQUEST", "message": "A valid JSON body with key and name is required."}})
			return
		}
		created, err := service.Create(c.Request.Context(), project.CreateInput{
			Key: strings.TrimSpace(req.Key), Name: req.Name, Description: req.Description,
			CreatedBySubject: CurrentPrincipal(c).Subject,
		})
		if err != nil {
			writeProjectError(c, err)
			return
		}
		c.JSON(http.StatusCreated, created)
	})

	api.GET("/projects", func(c *gin.Context) {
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
		var items any
		if c.GetString("project_role") == "SYSTEM_ADMIN" {
			items, err = service.List(c.Request.Context(), limit, offset)
		} else if access != nil {
			items, err = access.ListProjectsForSubject(c.Request.Context(), CurrentPrincipal(c).Subject, limit, offset)
		} else {
			err = project.ErrNotFound
		}
		if err != nil {
			writeProjectError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"items": items, "limit": limit, "offset": offset})
	})

	api.GET("/projects/:projectID", func(c *gin.Context) {
		item, err := service.GetByID(c.Request.Context(), c.Param("projectID"))
		if err != nil {
			writeProjectError(c, err)
			return
		}
		c.JSON(http.StatusOK, item)
	})
}

func queryInt(c *gin.Context, key string, fallback int) (int, error) {
	raw := c.Query(key)
	if raw == "" {
		return fallback, nil
	}
	return strconv.Atoi(raw)
}

func writeProjectError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, project.ErrInvalid):
		c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"code": "INVALID_PROJECT", "message": err.Error()}})
	case errors.Is(err, project.ErrConflict):
		c.JSON(http.StatusConflict, gin.H{"error": gin.H{"code": "PROJECT_KEY_CONFLICT", "message": "A project with this key already exists."}})
	case errors.Is(err, project.ErrNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": gin.H{"code": "PROJECT_NOT_FOUND", "message": "Project was not found."}})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"code": "INTERNAL_ERROR", "message": "The request could not be completed."}})
	}
}

var _ = http.MethodGet
