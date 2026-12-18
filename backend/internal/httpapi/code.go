package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/gitreadonly"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/repository"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/sourcecode"
)

func registerCodeRoutes(api *gin.RouterGroup, service *sourcecode.Service) {
	if service == nil {
		return
	}
	api.GET("/repositories/:id/files", func(c *gin.Context) {
		commitSHA := strings.TrimSpace(c.Query("commit_sha"))
		filePath := c.Query("path")
		if commitSHA == "" || filePath == "" || len(commitSHA) > 64 || len(filePath) > 1024 {
			c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{
				"code": "INVALID_CODE_REFERENCE", "message": "commit_sha and a bounded relative path are required.",
			}})
			return
		}
		result, err := service.ReadFile(c.Request.Context(), c.Param("id"), commitSHA, filePath)
		if err != nil {
			writeCodeReadError(c, err)
			return
		}
		c.JSON(http.StatusOK, result)
	})
}

func writeCodeReadError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, repository.ErrNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": gin.H{"code": "REPOSITORY_NOT_FOUND", "message": "Repository was not found."}})
	case errors.Is(err, repository.ErrInvalid):
		c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"code": "INVALID_REPOSITORY", "message": "Repository reference is invalid."}})
	case errors.Is(err, gitreadonly.ErrInvalidReference):
		c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"code": "INVALID_CODE_REFERENCE", "message": "The commit or relative file path is invalid, or the object is unavailable."}})
	case errors.Is(err, gitreadonly.ErrBlobTooLarge):
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": gin.H{"code": "CODE_FILE_TOO_LARGE", "message": "The requested source file exceeds the configured size limit."}})
	case errors.Is(err, sourcecode.ErrBinaryFile):
		c.JSON(http.StatusUnsupportedMediaType, gin.H{"error": gin.H{"code": "BINARY_FILE_UNSUPPORTED", "message": "Only UTF-8 text files are exposed by this endpoint."}})
	case errors.Is(err, sourcecode.ErrNotReady):
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": gin.H{"code": "CODE_READER_NOT_READY", "message": "The code reader or evidence store is not configured."}})
	default:
		c.JSON(http.StatusBadGateway, gin.H{"error": gin.H{"code": "CODE_SOURCE_ERROR", "message": "The pinned source file could not be read or recorded."}})
	}
}
