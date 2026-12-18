package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/codeindex"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/codegraph"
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
		"INSERT INTO source_snapshots (repository_id, commit_sha, tree_sha, parser_version, status, type_checked_packages)\n"+
			"VALUES ($1, $2, $3, $4, $5, $6)\n"+
			"ON CONFLICT (repository_id, commit_sha)\n"+
			"DO UPDATE SET tree_sha = EXCLUDED.tree_sha, parser_version = EXCLUDED.parser_version, status = EXCLUDED.status, type_checked_packages = EXCLUDED.type_checked_packages\n"+
			"RETURNING id::text",
		repositoryID, commitSHA, treeSHA, result.ParserVersion, status, result.TypeCheckedPackages,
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


func (r *CodeIndexRepository) GetSnapshotSummary(ctx context.Context, repositoryID, commitSHA string) (codegraph.SnapshotSummary, error) {
	var summary codegraph.SnapshotSummary
	err := r.db.QueryRow(ctx,
		"SELECT s.id::text, s.repository_id::text, s.commit_sha, COALESCE(s.tree_sha, ''), "+
			"COALESCE(s.parser_version, ''), s.status, s.type_checked_packages, s.created_at, "+
			"(SELECT count(*) FROM code_source_files f WHERE f.snapshot_id = s.id), "+
			"(SELECT count(*) FROM code_symbols sym WHERE sym.snapshot_id = s.id), "+
			"(SELECT count(*) FROM code_edges e WHERE e.snapshot_id = s.id) "+
			"FROM source_snapshots s WHERE s.repository_id = $1 AND s.commit_sha = $2",
		repositoryID, commitSHA,
	).Scan(
		&summary.SnapshotID, &summary.RepositoryID, &summary.CommitSHA, &summary.TreeSHA,
		&summary.ParserVersion, &summary.Status, &summary.TypeCheckedPackages, &summary.CreatedAt,
		&summary.Files, &summary.Symbols, &summary.Edges,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return codegraph.SnapshotSummary{}, codegraph.ErrSnapshotNotFound
	}
	if err != nil {
		return codegraph.SnapshotSummary{}, err
	}
	return summary, nil
}

func (r *CodeIndexRepository) ListSymbols(
	ctx context.Context, repositoryID, commitSHA, query, kind string, limit, offset int,
) ([]codegraph.Symbol, int, error) {
	const from = " FROM code_symbols sym " +
		"JOIN source_snapshots snap ON snap.id = sym.snapshot_id " +
		"JOIN code_source_files srcfile ON srcfile.id = sym.source_file_id "
	const where = " WHERE snap.repository_id = $1 AND snap.commit_sha = $2 " +
		"AND ($3 = '' OR position(lower($3) in lower(sym.name)) > 0 " +
		"OR position(lower($3) in lower(sym.qualified_name)) > 0) " +
		"AND ($4 = '' OR sym.symbol_kind = $4) "
	var total int
	if err := r.db.QueryRow(ctx, "SELECT count(*)"+from+where, repositoryID, commitSHA, query, kind).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.db.Query(ctx,
		"SELECT sym.id::text, sym.symbol_key, sym.symbol_kind, sym.name, sym.qualified_name, "+
			"srcfile.path, sym.language, sym.line_start, sym.line_end, sym.signature "+
			from+where+
			"ORDER BY srcfile.path, sym.line_start, sym.name LIMIT $5 OFFSET $6",
		repositoryID, commitSHA, query, kind, limit, offset,
	)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := make([]codegraph.Symbol, 0)
	for rows.Next() {
		var item codegraph.Symbol
		if err := rows.Scan(
			&item.ID, &item.Key, &item.Kind, &item.Name, &item.QualifiedName,
			&item.Path, &item.Language, &item.LineStart, &item.LineEnd, &item.Signature,
		); err != nil {
			return nil, 0, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *CodeIndexRepository) ListEdges(
	ctx context.Context, repositoryID, commitSHA, relationType, resolution string, limit, offset int,
) ([]codegraph.Edge, int, error) {
	const from = " FROM code_edges e " +
		"JOIN source_snapshots snap ON snap.id = e.snapshot_id " +
		"JOIN code_symbols src ON src.id = e.source_symbol_id " +
		"JOIN code_source_files srcfile ON srcfile.id = src.source_file_id "
	const where = " WHERE snap.repository_id = $1 AND snap.commit_sha = $2 " +
		"AND ($3 = '' OR e.relation_type = $3) " +
		"AND ($4 = '' OR e.resolution_status = $4) "
	var total int
	if err := r.db.QueryRow(ctx, "SELECT count(*)"+from+where, repositoryID, commitSHA, relationType, resolution).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.db.Query(ctx,
		"SELECT e.id::text, e.relation_type, src.name, src.qualified_name, srcfile.path, "+
			"COALESCE(dst.name, ''), COALESCE(dst.qualified_name, ''), COALESCE(dstfile.path, ''), "+
			"e.target_ref, e.resolution_status, e.line_number "+
			from+
			"LEFT JOIN code_symbols dst ON dst.id = e.target_symbol_id "+
			"LEFT JOIN code_source_files dstfile ON dstfile.id = dst.source_file_id "+
			where+
			"ORDER BY srcfile.path, e.line_number, e.relation_type LIMIT $5 OFFSET $6",
		repositoryID, commitSHA, relationType, resolution, limit, offset,
	)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := make([]codegraph.Edge, 0)
	for rows.Next() {
		var item codegraph.Edge
		if err := rows.Scan(
			&item.ID, &item.RelationType, &item.SourceName, &item.SourceQualifiedName, &item.SourcePath,
			&item.TargetName, &item.TargetQualifiedName, &item.TargetPath,
			&item.TargetRef, &item.ResolutionStatus, &item.LineNumber,
		); err != nil {
			return nil, 0, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}
