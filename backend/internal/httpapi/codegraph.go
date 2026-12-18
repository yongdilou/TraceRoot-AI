package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/codegraph"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/repository"
)

func registerCodeGraphRoutes(api *gin.RouterGroup, service *codegraph.Service) {
	if service == nil {
		return
	}
	api.GET("/repositories/:id/index", func(c *gin.Context) {
		commitSHA := strings.TrimSpace(c.Query("commit_sha"))
		if commitSHA == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"code": "COMMIT_SHA_REQUIRED", "message": "A full commit_sha query parameter is required."}})
			return
		}
		summary, err := service.GetSnapshot(c.Request.Context(), c.Param("id"), commitSHA)
		if err != nil {
			writeCodeGraphError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{
			"snapshot_id": summary.SnapshotID,
			"repository_id": summary.RepositoryID,
			"commit_sha": summary.CommitSHA,
			"tree_sha": summary.TreeSHA,
			"parser_version": summary.ParserVersion,
			"status": summary.Status,
			"type_checked_packages": summary.TypeCheckedPackages,
			"created_at": summary.CreatedAt,
			"files": summary.Files,
			"symbols": summary.Symbols,
			"edges": summary.Edges,
		})
	})

	api.GET("/repositories/:id/symbols", func(c *gin.Context) {
		limit, err := queryInt(c, "limit", 50)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"code": "INVALID_LIMIT", "message": "limit must be between 1 and 100"}})
			return
		}
		offset, err := queryInt(c, "offset", 0)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"code": "INVALID_OFFSET", "message": "offset must be non-negative"}})
			return
		}
		page, err := service.FindSymbols(
			c.Request.Context(), c.Param("id"), strings.TrimSpace(c.Query("commit_sha")),
			c.Query("q"), c.Query("kind"), limit, offset,
		)
		if err != nil {
			writeCodeGraphError(c, err)
			return
		}
		items := make([]gin.H, 0, len(page.Items))
		for _, item := range page.Items {
			items = append(items, gin.H{
				"id": item.ID, "symbol_key": item.Key, "kind": item.Kind,
				"name": item.Name, "qualified_name": item.QualifiedName,
				"path": item.Path, "language": item.Language,
				"line_start": item.LineStart, "line_end": item.LineEnd,
				"signature": item.Signature,
			})
		}
		c.JSON(http.StatusOK, gin.H{"items": items, "total": page.Total, "limit": page.Limit, "offset": page.Offset})
	})

	api.GET("/repositories/:id/call-chain", func(c *gin.Context) {
		commitSHA := strings.TrimSpace(c.Query("commit_sha"))
		symbolKey := strings.TrimSpace(c.Query("symbol_key"))
		if commitSHA == "" || symbolKey == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{
				"code": "CALL_CHAIN_ANCHORS_REQUIRED", "message": "A full commit_sha and exact symbol_key are required.",
			}})
			return
		}
		maxDepth, err := queryInt(c, "max_depth", 6)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"code": "INVALID_MAX_DEPTH", "message": "max_depth must be between 1 and 12"}})
			return
		}
		maxNodes, err := queryInt(c, "max_nodes", 100)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"code": "INVALID_MAX_NODES", "message": "max_nodes must be between 2 and 200"}})
			return
		}
		chain, err := service.TraceCallChain(c.Request.Context(), c.Param("id"), commitSHA, symbolKey, maxDepth, maxNodes)
		if err != nil {
			writeCodeGraphError(c, err)
			return
		}
		nodes := make([]gin.H, 0, len(chain.Nodes))
		for _, item := range chain.Nodes {
			nodes = append(nodes, gin.H{
				"id": item.ID, "symbol_key": item.Key, "kind": item.Kind, "name": item.Name,
				"qualified_name": item.QualifiedName, "path": item.Path, "language": item.Language,
				"line_start": item.LineStart, "line_end": item.LineEnd, "signature": item.Signature,
			})
		}
		edges := make([]gin.H, 0, len(chain.Edges))
		for _, item := range chain.Edges {
			edges = append(edges, gin.H{
				"id": item.ID, "relation_type": item.RelationType,
				"source_name": item.SourceName, "source_qualified_name": item.SourceQualifiedName,
				"source_path": item.SourcePath, "target_name": item.TargetName,
				"target_qualified_name": item.TargetQualifiedName, "target_path": item.TargetPath,
				"target_ref": item.TargetRef, "resolution_status": item.ResolutionStatus,
				"line_number": item.LineNumber,
			})
		}
		c.JSON(http.StatusOK, gin.H{
			"root": gin.H{"symbol_key": chain.Root.Key, "name": chain.Root.Name, "qualified_name": chain.Root.QualifiedName, "path": chain.Root.Path},
			"nodes": nodes, "edges": edges, "max_depth": chain.MaxDepth, "max_nodes": chain.MaxNodes,
			"truncated": chain.Truncated,
		})
	})

	api.GET("/repositories/:id/edges", func(c *gin.Context) {
		limit, err := queryInt(c, "limit", 50)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"code": "INVALID_LIMIT", "message": "limit must be between 1 and 100"}})
			return
		}
		offset, err := queryInt(c, "offset", 0)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"code": "INVALID_OFFSET", "message": "offset must be non-negative"}})
			return
		}
		page, err := service.FindEdges(
			c.Request.Context(), c.Param("id"), strings.TrimSpace(c.Query("commit_sha")),
			c.Query("relation_type"), c.Query("resolution_status"), limit, offset,
		)
		if err != nil {
			writeCodeGraphError(c, err)
			return
		}
		items := make([]gin.H, 0, len(page.Items))
		for _, item := range page.Items {
			items = append(items, gin.H{
				"id": item.ID, "relation_type": item.RelationType,
				"source_name": item.SourceName, "source_qualified_name": item.SourceQualifiedName,
				"source_path": item.SourcePath,
				"target_name": item.TargetName, "target_qualified_name": item.TargetQualifiedName,
				"target_path": item.TargetPath, "target_ref": item.TargetRef,
				"resolution_status": item.ResolutionStatus, "line_number": item.LineNumber,
			})
		}
		c.JSON(http.StatusOK, gin.H{"items": items, "total": page.Total, "limit": page.Limit, "offset": page.Offset})
	})
}

func writeCodeGraphError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, codegraph.ErrInvalidQuery), errors.Is(err, repository.ErrInvalid):
		c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"code": "INVALID_CODE_GRAPH_QUERY", "message": "The commit, filter or pagination parameters are invalid."}})
	case errors.Is(err, repository.ErrNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": gin.H{"code": "REPOSITORY_NOT_FOUND", "message": "Repository was not found."}})
	case errors.Is(err, codegraph.ErrSnapshotNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": gin.H{"code": "CODE_SNAPSHOT_NOT_FOUND", "message": "No structural index exists for this repository commit."}})
	case errors.Is(err, codegraph.ErrSymbolNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": gin.H{"code": "CODE_SYMBOL_NOT_FOUND", "message": "The requested symbol key does not exist in this commit snapshot."}})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"code": "CODE_GRAPH_QUERY_FAILED", "message": "The indexed code graph could not be queried."}})
	}
}
