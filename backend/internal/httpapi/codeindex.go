package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/gitreadonly"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/repository"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/sourceindex"
)

type createCodeIndexRequest struct {
	CommitSHA string `json:"commit_sha" binding:"required"`
	MaxFiles  int    `json:"max_files"`
}

func registerCodeIndexRoutes(api *gin.RouterGroup, service *sourceindex.Service) {
	if service == nil {
		return
	}
	api.POST("/repositories/:id/index", func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 8<<10)
		var req createCodeIndexRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{
				"code": "INVALID_REQUEST", "message": "A JSON body with a full commit_sha is required.",
			}})
			return
		}
		response, err := service.Index(c.Request.Context(), c.Param("id"), strings.TrimSpace(req.CommitSHA), req.MaxFiles)
		if err != nil {
			writeCodeIndexError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{
			"snapshot_id": response.SnapshotID,
			"repository_id": response.RepositoryID,
			"commit_sha": response.CommitSHA,
			"tree_sha": response.TreeSHA,
			"parser_version": response.ParserVersion,
			"type_checked_packages": response.TypeCheckedPackages,
			"status": response.Status,
			"files_found": response.FilesFound,
			"files_indexed": response.FilesIndexed,
			"symbols": response.Symbols,
			"edges": response.Edges,
			"truncated": response.Truncated,
			"warnings": response.Warnings,
		})
	})
}

func writeCodeIndexError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, sourceindex.ErrInvalid), errors.Is(err, repository.ErrInvalid), errors.Is(err, gitreadonly.ErrInvalidReference):
		c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{
			"code": "INVALID_CODE_INDEX_REQUEST", "message": "The repository, commit SHA or indexing limit is invalid.",
		}})
	case errors.Is(err, repository.ErrNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": gin.H{
			"code": "REPOSITORY_NOT_FOUND", "message": "Repository was not found.",
		}})
	case errors.Is(err, sourceindex.ErrNoSourceFiles):
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": gin.H{
			"code": "NO_SUPPORTED_SOURCE_FILES", "message": "No supported source files were found at this commit.",
		}})
	case errors.Is(err, sourceindex.ErrNotReady):
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": gin.H{
			"code": "CODE_INDEX_NOT_READY", "message": "The code indexer or persistence store is not configured.",
		}})
	case errors.Is(err, gitreadonly.ErrTreeTooLarge), errors.Is(err, gitreadonly.ErrBlobTooLarge):
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": gin.H{
			"code": "SOURCE_INDEX_LIMIT_EXCEEDED", "message": "The source tree or a source file exceeds the configured safety limit.",
		}})
	default:
		c.JSON(http.StatusBadGateway, gin.H{"error": gin.H{
			"code": "CODE_INDEX_FAILED", "message": "The commit-scoped source index could not be created.",
		}})
	}
}
