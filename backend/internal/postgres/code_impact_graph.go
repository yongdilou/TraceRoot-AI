package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/codeimpact"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/gitreadonly"
)

type graphSnapshot struct {
	side      string
	commitSHA string
}

type graphSymbol struct {
	id            string
	key           string
	kind          string
	name          string
	qualifiedName string
	path          string
	depth         int
}

func (r *CodeImpactRepository) AnalyzeCallGraph(
	ctx context.Context, projectID, repositoryID, baselineSHA, candidateSHA string,
	changed []gitreadonly.ChangedPath, maxDepth, maxNodes, maxEdges int,
) ([]codeimpact.CallGraph, bool, error) {
	if len(changed) == 0 {
		return []codeimpact.CallGraph{}, false, nil
	}
	if maxDepth < 1 || maxDepth > 8 || maxNodes < 2 || maxNodes > 500 || maxEdges < 1 || maxEdges > 2000 {
		return nil, false, errors.New("invalid call graph traversal bounds")
	}

	snapshots := []graphSnapshot{
		{side: "BASELINE", commitSHA: baselineSHA},
		{side: "CANDIDATE", commitSHA: candidateSHA},
	}
	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, false, err
	}
	defer tx.Rollback(ctx)

	results := make([]codeimpact.CallGraph, 0, len(snapshots))
	anyTruncated := false
	for _, snapshot := range snapshots {
		result, err := r.analyzeSnapshotCallGraph(ctx, tx, projectID, repositoryID, snapshot, changed, maxDepth, maxNodes, maxEdges)
		if err != nil {
			return nil, false, err
		}
		results = append(results, result)
		anyTruncated = anyTruncated || result.Truncated || result.DepthLimited
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, false, err
	}
	return results, anyTruncated, nil
}

func (r *CodeImpactRepository) analyzeSnapshotCallGraph(
	ctx context.Context, tx pgx.Tx, projectID, repositoryID string, snapshot graphSnapshot,
	changed []gitreadonly.ChangedPath, maxDepth, maxNodes, maxEdges int,
) (codeimpact.CallGraph, error) {
	result := codeimpact.CallGraph{
		SnapshotSide: snapshot.side, CommitSHA: snapshot.commitSHA,
		AnalysisStatus: "SNAPSHOT_NOT_INDEXED", DepthLimit: maxDepth,
		Nodes: []codeimpact.CallGraphNode{}, Edges: []codeimpact.CallGraphEdge{},
	}

	var snapshotID string
	err := tx.QueryRow(ctx,
		`SELECT ss.id::text, ss.status
		 FROM source_snapshots ss
		 JOIN repositories r ON r.id = ss.repository_id
		 WHERE r.project_id = $1 AND ss.repository_id = $2 AND ss.commit_sha = $3
		 LIMIT 1`,
		projectID, repositoryID, snapshot.commitSHA,
	).Scan(&snapshotID, &result.SnapshotStatus)
	if errors.Is(err, pgx.ErrNoRows) {
		return result, nil
	}
	if err != nil {
		return result, err
	}

	expectedPaths := make([]string, 0, len(changed))
	for _, item := range changed {
		if snapshot.side == "BASELINE" && item.ChangeType != "A" {
			expectedPaths = append(expectedPaths, item.Path)
		}
		if snapshot.side == "CANDIDATE" && item.ChangeType != "D" {
			expectedPaths = append(expectedPaths, item.Path)
		}
	}
	if len(expectedPaths) > 0 {
		err = tx.QueryRow(ctx,
			`WITH expected(path) AS (SELECT unnest($2::text[]))
			 SELECT count(*)::int
			 FROM expected p
			 LEFT JOIN code_source_files f ON f.snapshot_id = $1 AND f.path = p.path
			 WHERE f.id IS NULL OR f.parse_status <> 'INDEXED'`,
			snapshotID, expectedPaths,
		).Scan(&result.PartialChangedFileCount)
		if err != nil {
			return result, err
		}
	}

	err = tx.QueryRow(ctx,
		`SELECT count(*)::int
		 FROM code_edges
		 WHERE snapshot_id = $1
		   AND relation_type IN ('CALLS', 'EXECUTES_SQL')
		   AND resolution_status <> 'RESOLVED'`,
		snapshotID,
	).Scan(&result.UnresolvedCallEdgeCount)
	if err != nil {
		return result, err
	}

	seedPaths := make([]string, 0, len(changed))
	for _, item := range changed {
		seedPaths = append(seedPaths, item.Path)
	}
	rows, err := tx.Query(ctx,
		`SELECT sym.id::text, sym.symbol_key, sym.symbol_kind, sym.name,
		        sym.qualified_name, srcfile.path
		 FROM code_symbols sym
		 JOIN code_source_files srcfile ON srcfile.id = sym.source_file_id
		 WHERE sym.snapshot_id = $1 AND srcfile.path = ANY($2::text[])
		 ORDER BY srcfile.path, sym.line_start, sym.symbol_key
		 LIMIT $3`,
		snapshotID, seedPaths, maxNodes+1,
	)
	if err != nil {
		return result, err
	}

	known := make(map[string]bool, maxNodes)
	queued := make(map[string]bool, maxNodes)
	expanded := make(map[string]bool, maxNodes)
	frontier := make([]string, 0, maxNodes)
	for rows.Next() {
		var item graphSymbol
		if err := rows.Scan(&item.id, &item.key, &item.kind, &item.name, &item.qualifiedName, &item.path); err != nil {
			rows.Close()
			return result, err
		}
		if len(result.Nodes) >= maxNodes {
			result.Truncated = true
			break
		}
		result.Nodes = append(result.Nodes, codeimpact.CallGraphNode{
			SymbolKey: item.key, Kind: item.kind, Name: item.name,
			QualifiedName: item.qualifiedName, Path: item.path,
			Depth: 0, Role: "CHANGED_SYMBOL",
		})
		known[item.id] = true
		queued[item.id] = true
		frontier = append(frontier, item.id)
	}
	rowsErr := rows.Err()
	rows.Close()
	if rowsErr != nil {
		return result, rowsErr
	}
	result.SeedCount = len(frontier)

	if result.SeedCount == 0 {
		if result.SnapshotStatus == "INDEXED" && result.PartialChangedFileCount == 0 {
			result.AnalysisStatus = "NO_CHANGED_SYMBOLS"
		} else {
			result.AnalysisStatus = "NO_SEEDS_WITH_INDEX_GAPS"
		}
		result.NodeCount = len(result.Nodes)
		return result, nil
	}

	for depth := 1; depth <= maxDepth && len(frontier) > 0 && !result.Truncated; depth++ {
		for _, id := range frontier {
			expanded[id] = true
		}
		remainingEdges := maxEdges - len(result.Edges)
		if remainingEdges <= 0 {
			result.Truncated = true
			break
		}

		edgeRows, queryErr := tx.Query(ctx,
			`SELECT e.relation_type, e.line_number,
			        src.id::text, src.symbol_key, src.symbol_kind, src.name, src.qualified_name, srcfile.path,
			        dst.id::text, dst.symbol_key, dst.symbol_kind, dst.name, dst.qualified_name, dstfile.path
			 FROM code_edges e
			 JOIN code_symbols src ON src.id = e.source_symbol_id
			 JOIN code_source_files srcfile ON srcfile.id = src.source_file_id
			 JOIN code_symbols dst ON dst.id = e.target_symbol_id
			 JOIN code_source_files dstfile ON dstfile.id = dst.source_file_id
			 WHERE e.snapshot_id = $1
			   AND e.target_symbol_id IN (SELECT unnest($2::text[])::uuid)
			   AND e.relation_type IN ('CALLS', 'EXECUTES_SQL')
			   AND e.resolution_status = 'RESOLVED'
			   AND e.target_symbol_id IS NOT NULL
			 ORDER BY srcfile.path, e.line_number, e.relation_type, src.symbol_key
			 LIMIT $3`,
			snapshotID, frontier, remainingEdges+1,
		)
		if queryErr != nil {
			return result, queryErr
		}

		nextFrontier := make([]string, 0)
		readCount := 0
		for edgeRows.Next() {
			readCount++
			if readCount > remainingEdges {
				result.Truncated = true
				break
			}

			var relation string
			var lineNumber int
			var source, target graphSymbol
			if scanErr := edgeRows.Scan(
				&relation, &lineNumber,
				&source.id, &source.key, &source.kind, &source.name, &source.qualifiedName, &source.path,
				&target.id, &target.key, &target.kind, &target.name, &target.qualifiedName, &target.path,
			); scanErr != nil {
				edgeRows.Close()
				return result, scanErr
			}

			if !known[source.id] {
				if len(result.Nodes) >= maxNodes {
					result.Truncated = true
					break
				}
				known[source.id] = true
				source.depth = depth
				result.Nodes = append(result.Nodes, codeimpact.CallGraphNode{
					SymbolKey: source.key, Kind: source.kind, Name: source.name,
					QualifiedName: source.qualifiedName, Path: source.path,
					Depth: depth, Role: "CALLER",
				})
			}

			result.Edges = append(result.Edges, codeimpact.CallGraphEdge{
				SourceSymbolKey: source.key, TargetSymbolKey: target.key,
				SourceQualifiedName: source.qualifiedName, TargetQualifiedName: target.qualifiedName,
				SourcePath: source.path, TargetPath: target.path,
				RelationType: relation, LineNumber: lineNumber, Depth: depth,
			})

			if !expanded[source.id] && !queued[source.id] {
				queued[source.id] = true
				nextFrontier = append(nextFrontier, source.id)
			}
		}
		edgeErr := edgeRows.Err()
		edgeRows.Close()
		if edgeErr != nil {
			return result, edgeErr
		}
		frontier = nextFrontier
		if depth == maxDepth && len(frontier) > 0 {
			result.DepthLimited = true
		}
	}

	result.NodeCount = len(result.Nodes)
	result.EdgeCount = len(result.Edges)
	switch {
	case result.Truncated || result.DepthLimited:
		result.AnalysisStatus = "ANALYZED_TRUNCATED"
	case result.SnapshotStatus != "INDEXED" || result.UnresolvedCallEdgeCount > 0 || result.PartialChangedFileCount > 0:
		result.AnalysisStatus = "ANALYZED_WITH_GAPS"
	case result.EdgeCount == 0:
		result.AnalysisStatus = "NO_RESOLVED_CALLERS"
	default:
		result.AnalysisStatus = "ANALYZED"
	}
	return result, nil
}
