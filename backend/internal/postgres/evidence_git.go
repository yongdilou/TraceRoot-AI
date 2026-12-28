package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/gitreadonly"
)

func (r *EvidenceRepository) CreateGitBlobEvidence(
	ctx context.Context,
	projectID string,
	snapshot gitreadonly.FileSnapshot,
	redactedContent string,
) (string, error) {
	payload, err := json.Marshal(map[string]any{
		"repository_id": snapshot.RepositoryID,
		"commit_sha": snapshot.CommitSHA,
		"path": snapshot.Path,
		"blob_sha": snapshot.BlobSHA,
		"content_sha256": snapshot.ContentSHA256,
		"content": redactedContent,
	})
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(payload)
	payloadHash := hex.EncodeToString(sum[:])
	locator, err := json.Marshal(map[string]any{
		"repository_id": snapshot.RepositoryID,
		"path": snapshot.Path,
		"commit_sha": snapshot.CommitSHA,
		"blob_sha": snapshot.BlobSHA,
	})
	if err != nil {
		return "", err
	}
	provenance, err := json.Marshal(map[string]any{
		"source_type": "GIT",
		"collection_method": "READ_ONLY_COMMIT_PINNED_BLOB_READ",
		"captured_at": time.Now().UTC().Format(time.RFC3339Nano),
		"redaction_profile": "source-code-secrets-v1",
		"original_content_sha256": snapshot.ContentSHA256,
	})
	if err != nil {
		return "", err
	}
	taint, _ := json.Marshal([]string{"untrusted_repository_content", "source_code", "secret_scan_redacted"})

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
		) VALUES ($1, 'GIT_BLOB', $2, $3, $4, $5, $6, 'ACTIVE')
		RETURNING id::text
	`, projectID, locator, snapshot.CommitSHA, snapshot.ContentSHA256, provenance, taint).Scan(&evidenceID)
	if err != nil {
		return "", err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO evidence_payloads (evidence_id, payload, payload_sha256)
		VALUES ($1, $2, $3)
	`, evidenceID, payload, payloadHash)
	if err != nil {
		return "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", err
	}
	return evidenceID, nil
}

// Keep the pool type referenced here so this file's repository contract remains explicit.
var _ *pgxpool.Pool
