package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/elasticsearch"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/logsearch"
)

type EvidenceRepository struct {
	db *pgxpool.Pool
}

func NewEvidenceRepository(db *pgxpool.Pool) *EvidenceRepository {
	return &EvidenceRepository{db: db}
}

// CreateLogEvidence persists a redacted source snapshot and its provenance atomically.
// If either insert fails, neither the evidence record nor its payload becomes visible.
func (r *EvidenceRepository) CreateLogEvidence(
	ctx context.Context,
	projectID string,
	hit elasticsearch.Hit,
	search logsearch.NormalizedSearch,
) (string, error) {
	payload := map[string]any{
		"index": hit.Index,
		"document_id": hit.ID,
		"source": hit.Source,
	}
	payloadJSON, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(payloadJSON)
	hash := hex.EncodeToString(sum[:])

	locator, err := json.Marshal(map[string]any{
		"index": hit.Index,
		"document_id": hit.ID,
		"window_from": search.From,
		"window_to": search.To,
	})
	if err != nil {
		return "", err
	}
	provenance, err := json.Marshal(map[string]any{
		"source_type": "ELASTICSEARCH",
		"collection_method": "READ_ONLY_SEARCH",
		"captured_at": time.Now().UTC().Format(time.RFC3339Nano),
		"query_anchor_hash": queryAnchorHash(search),
		"redaction_profile": "default-sensitive-fields-v1",
	})
	if err != nil {
		return "", err
	}
	taint, _ := json.Marshal([]string{"untrusted_runtime_log", "external_source", "redacted_snapshot"})

	tx, err := r.db.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)

	var evidenceID string
	err = tx.QueryRow(ctx, `
		INSERT INTO evidence (
			project_id, evidence_type, source_locator, source_version,
			content_hash, provenance, taint_labels, lifecycle_status
		) VALUES ($1, 'ELASTICSEARCH_LOG', $2, $3, $4, $5, $6, 'ACTIVE')
		RETURNING id::text
	`, projectID, locator, hit.Index, hash, provenance, taint).Scan(&evidenceID)
	if err != nil {
		return "", err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO evidence_payloads (evidence_id, payload, payload_sha256)
		VALUES ($1, $2, $3)
	`, evidenceID, payloadJSON, hash)
	if err != nil {
		return "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", err
	}
	return evidenceID, nil
}

func queryAnchorHash(search logsearch.NormalizedSearch) string {
	anchors := map[string]string{
		"request_id": search.RequestID,
		"trace_id": search.TraceID,
		"business_id": search.BusinessID,
		"service": search.Service,
		"commit_sha": search.CommitSHA,
		"deployment_id": search.DeploymentID,
		"environment": search.Environment,
		"from": search.From,
		"to": search.To,
	}
	raw, _ := json.Marshal(anchors)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}
