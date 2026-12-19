package postgres

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/reconciliation"
)

type ReconciliationRepository struct { db *pgxpool.Pool }

func NewReconciliationRepository(db *pgxpool.Pool) *ReconciliationRepository {
	return &ReconciliationRepository{db: db}
}

// ListRevalidationCandidates returns only explicit persisted dependencies whose evidence
// is stale/expired or whose Git source baseline changed/cannot be compared.
func (r *ReconciliationRepository) ListRevalidationCandidates(ctx context.Context, projectID string, limit int) ([]reconciliation.Item, bool, error) {
	const query = `
WITH evidence_assessment AS (
	SELECT
		e.id::text AS evidence_id,
		e.evidence_type,
		e.lifecycle_status,
		CASE
			WHEN e.lifecycle_status <> 'ACTIVE' THEN 'STALE'
			WHEN e.expires_at IS NOT NULL AND e.expires_at <= now() THEN 'EXPIRED'
			ELSE 'CURRENT'
		END AS freshness,
		COALESCE(e.expires_at::text, '') AS expires_at,
		COALESCE(e.source_version, '') AS source_version,
		CASE
			WHEN e.evidence_type <> 'GIT_BLOB' THEN 'NOT_COMPARABLE'
			WHEN original.id IS NULL THEN 'ORIGINAL_SNAPSHOT_NOT_INDEXED'
			WHEN newer.id IS NULL THEN 'NO_NEWER_INDEXED_SNAPSHOT'
			WHEN newer.content_sha256 IS NULL AND newer.status = 'PARTIAL' THEN 'PARTIAL_SNAPSHOT_INCOMPLETE'
			WHEN newer.content_sha256 IS NULL THEN 'SOURCE_PATH_MISSING'
			WHEN newer.content_sha256 IS DISTINCT FROM e.content_hash THEN 'SOURCE_CONTENT_CHANGED'
			ELSE 'SOURCE_CONTENT_UNCHANGED'
		END AS source_assessment,
		COALESCE(e.source_locator->>'path', '') AS source_path,
		COALESCE(e.source_locator->>'commit_sha', '') AS original_commit_sha,
		COALESCE(newer.commit_sha, '') AS compared_commit_sha,
		e.content_hash,
		COALESCE(newer.content_sha256, '') AS compared_content_hash
	FROM evidence e
	LEFT JOIN LATERAL (
		SELECT ss.id, ss.repository_id, ss.commit_sha, ss.status, ss.created_at
		FROM source_snapshots ss
		WHERE e.evidence_type = 'GIT_BLOB'
		  AND ss.repository_id::text = e.source_locator->>'repository_id'
		  AND ss.commit_sha = e.source_locator->>'commit_sha'
		ORDER BY ss.created_at DESC
		LIMIT 1
	) original ON TRUE
	LEFT JOIN LATERAL (
		SELECT ss.id, ss.commit_sha, ss.status, ss.created_at, f.content_sha256
		FROM source_snapshots ss
		LEFT JOIN code_source_files f
		  ON f.snapshot_id = ss.id
		 AND f.path = COALESCE(e.source_locator->>'path', '')
		WHERE original.id IS NOT NULL
		  AND ss.repository_id = original.repository_id
		  AND ss.created_at > original.created_at
		  AND ss.commit_sha <> original.commit_sha
		  AND ss.status IN ('INDEXED','PARTIAL')
		ORDER BY ss.created_at DESC, ss.commit_sha DESC
		LIMIT 1
	) newer ON TRUE
	WHERE e.project_id = $1
),
reasons AS (
	SELECT
		ea.*,
		CASE
			WHEN ea.lifecycle_status <> 'ACTIVE' THEN 'EVIDENCE_NOT_ACTIVE'
			WHEN ea.freshness = 'EXPIRED' THEN 'EVIDENCE_EXPIRED'
			WHEN ea.source_assessment IN (
				'ORIGINAL_SNAPSHOT_NOT_INDEXED',
				'NO_NEWER_INDEXED_SNAPSHOT',
				'PARTIAL_SNAPSHOT_INCOMPLETE',
				'SOURCE_PATH_MISSING',
				'SOURCE_CONTENT_CHANGED'
			) THEN ea.source_assessment
			ELSE ''
		END AS reason_code
	FROM evidence_assessment ea
),
dependencies AS (
	SELECT
		'CLAIM'::text AS subject_kind,
		c.id::text AS subject_id,
		c.claim_key || ' · r' || c.revision::text AS subject_label,
		c.epistemic_status AS subject_status,
		ce.relation_type,
		r.*
	FROM claim_evidence ce
	JOIN claims c ON c.id = ce.claim_id AND c.project_id = ce.project_id
	JOIN reasons r ON r.evidence_id = ce.evidence_id
	WHERE ce.project_id = $1 AND r.reason_code <> ''

	UNION ALL

	SELECT
		'HYPOTHESIS', h.id::text, left(h.statement, 180), h.status,
		he.relation_type, r.*
	FROM hypothesis_evidence he
	JOIN hypotheses h ON h.id = he.hypothesis_id AND h.project_id = he.project_id
	JOIN reasons r ON r.evidence_id = he.evidence_id
	WHERE he.project_id = $1 AND r.reason_code <> ''

	UNION ALL

	SELECT
		'HYPOTHESIS_TEST', ht.id::text, ht.test_key, ht.result_status,
		hte.relation_type, r.*
	FROM hypothesis_test_evidence hte
	JOIN hypothesis_tests ht ON ht.id = hte.test_id AND ht.project_id = hte.project_id
	JOIN reasons r ON r.evidence_id = hte.evidence_id
	WHERE hte.project_id = $1 AND r.reason_code <> ''

	UNION ALL

	SELECT
		'NEGATIVE_KNOWLEDGE', nk.id::text,
		nk.category || ' · ' || left(nk.statement, 140),
		CASE
			WHEN latest.event_type = 'INVALIDATED' THEN 'INVALIDATED'
			WHEN nk.expires_at IS NOT NULL AND nk.expires_at <= now() THEN 'EXPIRED'
			WHEN latest.event_type IS NULL THEN 'LEGACY_UNAUDITED'
			ELSE 'ACTIVE'
		END,
		nke.relation_type, r.*
	FROM negative_knowledge_evidence nke
	JOIN negative_knowledge nk ON nk.id = nke.negative_knowledge_id AND nk.project_id = nke.project_id
	JOIN reasons r ON r.evidence_id = nke.evidence_id
	LEFT JOIN LATERAL (
		SELECT event_type
		FROM negative_knowledge_events
		WHERE negative_knowledge_id = nk.id
		ORDER BY sequence_no DESC
		LIMIT 1
	) latest ON TRUE
	WHERE nke.project_id = $1 AND r.reason_code <> ''
)
SELECT
	subject_kind, subject_id, subject_label, subject_status, relation_type,
	evidence_id, evidence_type, lifecycle_status, freshness, expires_at, source_version,
	source_assessment, source_path, original_commit_sha, compared_commit_sha,
	content_hash, compared_content_hash, reason_code,
	CASE reason_code
		WHEN 'EVIDENCE_NOT_ACTIVE' THEN 'Inspect the lifecycle event and capture replacement evidence if the source is still relevant.'
		WHEN 'EVIDENCE_EXPIRED' THEN 'Re-run the bounded source query or inspection and attach newly captured evidence.'
		WHEN 'SOURCE_CONTENT_CHANGED' THEN 'Inspect the commit-pinned diff, capture evidence at an explicitly selected commit, and rerun affected tests.'
		WHEN 'SOURCE_PATH_MISSING' THEN 'Check whether the source file was renamed or removed in the newer indexed snapshot before revising the linked assessment.'
		WHEN 'PARTIAL_SNAPSHOT_INCOMPLETE' THEN 'Complete a full source index before deciding whether the source file changed.'
		WHEN 'ORIGINAL_SNAPSHOT_NOT_INDEXED' THEN 'Index the exact source commit before attempting a source-version comparison.'
		WHEN 'NO_NEWER_INDEXED_SNAPSHOT' THEN 'Index an explicitly selected newer commit. The stored snapshot is not assumed to be the current deployed version.'
		ELSE 'Review the evidence and its dependency manually.'
	END AS recommended_action
FROM dependencies
ORDER BY reason_code, subject_kind, subject_id, evidence_id
LIMIT $2
`

	rows, err := r.db.Query(ctx, query, projectID, limit+1)
	if err != nil { return nil, false, err }
	defer rows.Close()

	items := make([]reconciliation.Item, 0, limit+1)
	for rows.Next() {
		var item reconciliation.Item
		if err := rows.Scan(
			&item.SubjectKind, &item.SubjectID, &item.SubjectLabel, &item.SubjectStatus, &item.RelationType,
			&item.EvidenceID, &item.EvidenceType, &item.EvidenceLifecycleStatus, &item.EvidenceFreshness,
			&item.EvidenceExpiresAt, &item.EvidenceSourceVersion, &item.SourceAssessment, &item.SourcePath,
			&item.OriginalCommitSHA, &item.ComparedCommitSHA, &item.CapturedContentHash, &item.ComparedContentHash,
			&item.ReasonCode, &item.RecommendedAction,
		); err != nil { return nil, false, err }
		items = append(items, item)
	}
	if err := rows.Err(); err != nil { return nil, false, err }
	truncated := len(items) > limit
	if truncated { items = items[:limit] }
	if items == nil { items = []reconciliation.Item{} }
	return items, truncated, nil
}
