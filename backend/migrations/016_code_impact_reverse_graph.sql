-- Optimize bounded reverse traversal of resolved, commit-scoped call/SQL edges.
-- The index is intentionally partial: unresolved edges are counted separately
-- and must never be used to manufacture a resolved caller relationship.
CREATE INDEX IF NOT EXISTS idx_code_edges_reverse_resolved
    ON code_edges(snapshot_id, target_symbol_id, relation_type, source_symbol_id)
    WHERE resolution_status = 'RESOLVED' AND target_symbol_id IS NOT NULL
      AND relation_type IN ('CALLS', 'EXECUTES_SQL');

COMMENT ON INDEX idx_code_edges_reverse_resolved IS
    'Supports bounded reverse caller traversal for commit-pinned impact previews; only resolved CALLS and EXECUTES_SQL edges are traversed.';
