package postgres

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/codeindex"
)

type CodeIndexRepository struct {
	db *pgxpool.Pool
}

func NewCodeIndexRepository(db *pgxpool.Pool) *CodeIndexRepository {
	return &CodeIndexRepository{db: db}
}

// CreateCodeIndex replaces the derived index for one immutable repository commit.
// The snapshot and all indexed rows become visible in one transaction.
func (r *CodeIndexRepository) CreateCodeIndex(
	ctx context.Context,
	repositoryID string,
	commitSHA string,
	treeSHA string,
	result codeindex.Result,
) (string, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)

	status := "INDEXED"
	if result.Partial {
		status = "PARTIAL"
	}
	var snapshotID string
	err = tx.QueryRow(ctx,
		"INSERT INTO source_snapshots (repository_id, commit_sha, tree_sha, parser_version, status)\n"+
			"VALUES ($1, $2, $3, $4, $5)\n"+
			"ON CONFLICT (repository_id, commit_sha)\n"+
			"DO UPDATE SET tree_sha = EXCLUDED.tree_sha, parser_version = EXCLUDED.parser_version, status = EXCLUDED.status\n"+
			"RETURNING id::text",
		repositoryID, commitSHA, treeSHA, result.ParserVersion, status,
	).Scan(&snapshotID)
	if err != nil {
		return "", err
	}

	// Derived rows are parser-versioned. Rebuilding a commit removes stale rows
	// atomically while preserving the stable source_snapshots identity.
	if _, err := tx.Exec(ctx, "DELETE FROM code_source_files WHERE snapshot_id = $1", snapshotID); err != nil {
		return "", err
	}

	fileIDs := make(map[string]string, len(result.Files))
	for _, file := range result.Files {
		var fileID string
		err := tx.QueryRow(ctx,
			"INSERT INTO code_source_files (snapshot_id, path, blob_sha, content_sha256, language, size_bytes, parse_status)\n"+
				"VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id::text",
			snapshotID, file.Path, file.BlobSHA, file.ContentSHA256, file.Language, file.SizeBytes, file.ParseStatus,
		).Scan(&fileID)
		if err != nil {
			return "", err
		}
		fileIDs[file.Path] = fileID
	}

	symbolIDs := make(map[string]string, len(result.Symbols))
	for _, symbol := range result.Symbols {
		fileID, ok := fileIDs[symbol.FilePath]
		if !ok {
			return "", fmt.Errorf("symbol %q references an unindexed source file", symbol.Key)
		}
		metadata, err := json.Marshal(nonNilMap(symbol.Metadata))
		if err != nil {
			return "", err
		}
		var symbolID string
		err = tx.QueryRow(ctx,
			"INSERT INTO code_symbols (snapshot_id, source_file_id, symbol_key, symbol_kind, name, qualified_name, language, line_start, line_end, signature, metadata)\n"+
				"VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11) RETURNING id::text",
			snapshotID, fileID, symbol.Key, symbol.Kind, symbol.Name, symbol.QualifiedName,
			symbol.Language, symbol.LineStart, symbol.LineEnd, symbol.Signature, metadata,
		).Scan(&symbolID)
		if err != nil {
			return "", err
		}
		symbolIDs[symbol.Key] = symbolID
	}

	for _, edge := range result.Edges {
		sourceID, ok := symbolIDs[edge.SourceKey]
		if !ok {
			return "", fmt.Errorf("edge source %q is not indexed", edge.SourceKey)
		}
		var targetID any
		if edge.TargetKey != "" {
			if resolvedID, exists := symbolIDs[edge.TargetKey]; exists {
				targetID = resolvedID
			}
		}
		metadata, err := json.Marshal(nonNilMap(edge.Metadata))
		if err != nil {
			return "", err
		}
		_, err = tx.Exec(ctx,
			"INSERT INTO code_edges (snapshot_id, source_symbol_id, target_symbol_id, relation_type, target_ref, resolution_status, line_number, metadata)\n"+
				"VALUES ($1, $2, $3, $4, $5, $6, $7, $8)",
			snapshotID, sourceID, targetID, edge.RelationType, edge.TargetRef,
			edge.Resolution, edge.LineNumber, metadata,
		)
		if err != nil {
			return "", err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return "", err
	}
	return snapshotID, nil
}

func nonNilMap(value map[string]any) map[string]any {
	if value == nil {
		return map[string]any{}
	}
	return value
}
