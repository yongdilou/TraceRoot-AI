package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/codegraph"
)

func (r *CodeIndexRepository) TraceCallChain(
	ctx context.Context,
	repositoryID, commitSHA, symbolKey string,
	maxDepth, maxNodes int,
) (codegraph.CallChain, error) {
	var snapshotID string
	err := r.db.QueryRow(ctx,
		"SELECT id::text FROM source_snapshots WHERE repository_id = $1 AND commit_sha = $2",
		repositoryID, commitSHA,
	).Scan(&snapshotID)
	if errors.Is(err, pgx.ErrNoRows) {
		return codegraph.CallChain{}, codegraph.ErrSnapshotNotFound
	}
	if err != nil {
		return codegraph.CallChain{}, err
	}

	root, rootID, err := loadCallChainRoot(ctx, r, snapshotID, symbolKey)
	if errors.Is(err, pgx.ErrNoRows) {
		return codegraph.CallChain{}, codegraph.ErrSymbolNotFound
	}
	if err != nil {
		return codegraph.CallChain{}, err
	}

	chain := codegraph.CallChain{
		Root: root, Nodes: []codegraph.Symbol{root},
		Edges: make([]codegraph.Edge, 0),
		MaxDepth: maxDepth, MaxNodes: maxNodes,
	}
	nodeIDs := map[string]bool{rootID: true}
	queue := []string{rootID}
	maxEdges := maxNodes * 4
	if maxEdges > 800 {
		maxEdges = 800
	}

	for depth := 0; depth < maxDepth && len(queue) > 0; depth++ {
		remainingEdges := maxEdges - len(chain.Edges)
		if remainingEdges <= 0 {
			chain.Truncated = true
			break
		}
		rows, queryErr := r.db.Query(ctx,
			"SELECT e.id::text, e.relation_type, e.target_ref, e.resolution_status, e.line_number, "+
				"src.id::text, src.symbol_key, src.symbol_kind, src.name, src.qualified_name, srcfile.path, src.language, src.line_start, src.line_end, src.signature, "+
				"dst.id::text, dst.symbol_key, dst.symbol_kind, dst.name, dst.qualified_name, dstfile.path, dst.language, dst.line_start, dst.line_end, dst.signature "+
				"FROM code_edges e "+
				"JOIN code_symbols src ON src.id = e.source_symbol_id "+
				"JOIN code_source_files srcfile ON srcfile.id = src.source_file_id "+
				"JOIN code_symbols dst ON dst.id = e.target_symbol_id "+
				"JOIN code_source_files dstfile ON dstfile.id = dst.source_file_id "+
				"WHERE e.snapshot_id = $1 AND src.id::text = ANY($2::text[]) "+
				"AND e.relation_type IN ('CALLS','EXECUTES_SQL') "+
				"AND e.resolution_status = 'RESOLVED' AND e.target_symbol_id IS NOT NULL "+
				"ORDER BY srcfile.path, e.line_number, e.relation_type, dstfile.path LIMIT $3",
			snapshotID, queue, remainingEdges,
		)
		if queryErr != nil {
			return codegraph.CallChain{}, queryErr
		}

		nextQueue := make([]string, 0)
		readCount := 0
		for rows.Next() {
			readCount++
			var edge codegraph.Edge
			var source, target codegraph.Symbol
			var sourceID, targetID string
			if scanErr := rows.Scan(
				&edge.ID, &edge.RelationType, &edge.TargetRef, &edge.ResolutionStatus, &edge.LineNumber,
				&sourceID, &source.Key, &source.Kind, &source.Name, &source.QualifiedName, &source.Path,
				&source.Language, &source.LineStart, &source.LineEnd, &source.Signature,
				&targetID, &target.Key, &target.Kind, &target.Name, &target.QualifiedName, &target.Path,
				&target.Language, &target.LineStart, &target.LineEnd, &target.Signature,
			); scanErr != nil {
				rows.Close()
				return codegraph.CallChain{}, scanErr
			}
			edge.SourceName = source.Name
			edge.SourceQualifiedName = source.QualifiedName
			edge.SourcePath = source.Path
			edge.TargetName = target.Name
			edge.TargetQualifiedName = target.QualifiedName
			edge.TargetPath = target.Path

			if !nodeIDs[sourceID] {
				if len(chain.Nodes) >= maxNodes {
					chain.Truncated = true
					continue
				}
				nodeIDs[sourceID] = true
				chain.Nodes = append(chain.Nodes, source)
			}
			if !nodeIDs[targetID] {
				if len(chain.Nodes) >= maxNodes {
					chain.Truncated = true
					continue
				}
				nodeIDs[targetID] = true
				chain.Nodes = append(chain.Nodes, target)
				if edge.RelationType == "CALLS" && depth+1 < maxDepth {
					nextQueue = append(nextQueue, targetID)
				}
			} else if edge.RelationType == "CALLS" && depth+1 < maxDepth {
				// Revisit is unnecessary: each symbol is expanded at most once.
			}
			chain.Edges = append(chain.Edges, edge)
			if len(chain.Edges) >= maxEdges {
				chain.Truncated = true
				break
			}
		}
		rowsErr := rows.Err()
		rows.Close()
		if rowsErr != nil {
			return codegraph.CallChain{}, rowsErr
		}
		if readCount >= remainingEdges {
			chain.Truncated = true
			break
		}
		queue = nextQueue
	}
	if len(queue) > 0 {
		chain.Truncated = true
	}
	return chain, nil
}

func loadCallChainRoot(
	ctx context.Context,
	r *CodeIndexRepository,
	snapshotID, symbolKey string,
) (codegraph.Symbol, string, error) {
	var item codegraph.Symbol
	var id string
	err := r.db.QueryRow(ctx,
		"SELECT sym.id::text, sym.symbol_key, sym.symbol_kind, sym.name, sym.qualified_name, "+
			"srcfile.path, sym.language, sym.line_start, sym.line_end, sym.signature "+
			"FROM code_symbols sym "+
			"JOIN code_source_files srcfile ON srcfile.id = sym.source_file_id "+
			"WHERE sym.snapshot_id = $1 AND sym.symbol_key = $2",
		snapshotID, symbolKey,
	).Scan(
		&id, &item.Key, &item.Kind, &item.Name, &item.QualifiedName,
		&item.Path, &item.Language, &item.LineStart, &item.LineEnd, &item.Signature,
	)
	if err != nil {
		return codegraph.Symbol{}, "", err
	}
	item.ID = id
	return item, id, nil
}
