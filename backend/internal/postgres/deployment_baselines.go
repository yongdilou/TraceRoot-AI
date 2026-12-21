package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/deploymentbaseline"
)

type DeploymentBaselineRepository struct { db *pgxpool.Pool }

func NewDeploymentBaselineRepository(db *pgxpool.Pool) *DeploymentBaselineRepository {
	return &DeploymentBaselineRepository{db: db}
}

type deploymentBaselineDigest struct {
	ProjectID string `json:"project_id"`
	RepositoryID string `json:"repository_id"`
	Environment string `json:"environment"`
	DeploymentID string `json:"deployment_id"`
	CommitSHA string `json:"commit_sha"`
	SourceKind string `json:"source_kind"`
	TrustStatus string `json:"trust_status"`
	EvidenceID string `json:"evidence_id,omitempty"`
	AttestationNote string `json:"attestation_note"`
	ActorType string `json:"actor_type"`
	ActorID string `json:"actor_id"`
	CreatedAt string `json:"created_at"`
}

const deploymentBaselineColumns = `
	db.id::text, db.project_id::text, db.repository_id::text, r.name,
	db.environment, db.deployment_id, db.commit_sha, db.source_kind,
	db.trust_status, COALESCE(db.evidence_id::text,''), db.attestation_note,
	db.actor_type, db.actor_id, db.created_at, db.record_hash
`

func scanDeploymentBaseline(row pgx.Row) (deploymentbaseline.Record, error) {
	var item deploymentbaseline.Record
	err := row.Scan(
		&item.ID, &item.ProjectID, &item.RepositoryID, &item.RepositoryName,
		&item.Environment, &item.DeploymentID, &item.CommitSHA, &item.SourceKind,
		&item.TrustStatus, &item.EvidenceID, &item.AttestationNote,
		&item.ActorType, &item.ActorID, &item.CreatedAt, &item.RecordHash,
	)
	return item, err
}

func (r *DeploymentBaselineRepository) Create(ctx context.Context, input deploymentbaseline.CreateInput) (deploymentbaseline.Record, error) {
	trustStatus := "ANONYMOUS_DECLARATION"
	if input.SourceKind == deploymentbaseline.SourceOTelReported {
		trustStatus = "UNVERIFIED_TELEMETRY"
	}
	createdAt := time.Now().UTC().Truncate(time.Microsecond)
	digestInput := deploymentBaselineDigest{
		ProjectID: input.ProjectID, RepositoryID: input.RepositoryID, Environment: input.Environment,
		DeploymentID: input.DeploymentID, CommitSHA: input.CommitSHA, SourceKind: string(input.SourceKind),
		TrustStatus: trustStatus, EvidenceID: input.EvidenceID, AttestationNote: input.AttestationNote,
		ActorType: "ANONYMOUS", ActorID: "", CreatedAt: createdAt.Format(time.RFC3339Nano),
	}
	raw, err := json.Marshal(digestInput)
	if err != nil { return deploymentbaseline.Record{}, err }
	sum := sha256.Sum256(raw)
	recordHash := hex.EncodeToString(sum[:])

	tx, err := r.db.Begin(ctx)
	if err != nil { return deploymentbaseline.Record{}, err }
	defer tx.Rollback(ctx)

	var id string
	err = tx.QueryRow(ctx, `
		INSERT INTO deployment_baselines (
			project_id, repository_id, environment, deployment_id, commit_sha,
			source_kind, trust_status, evidence_id, attestation_note,
			actor_type, actor_id, created_at, record_hash
		) VALUES (
			$1,$2,$3,$4,$5,$6,$7,NULLIF($8,'')::uuid,$9,'ANONYMOUS','',$10,$11
		)
		RETURNING id::text
	`, input.ProjectID, input.RepositoryID, input.Environment, input.DeploymentID, input.CommitSHA,
		string(input.SourceKind), trustStatus, input.EvidenceID, input.AttestationNote, createdAt, recordHash).Scan(&id)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) {
			switch pgErr.Code {
			case "23503":
				return deploymentbaseline.Record{}, deploymentbaseline.ErrNotFound
			case "P0001":
				return deploymentbaseline.Record{}, deploymentbaseline.ErrEvidenceMismatch
			}
		}
		return deploymentbaseline.Record{}, fmt.Errorf("insert deployment baseline: %w", err)
	}
	item, err := scanDeploymentBaseline(tx.QueryRow(ctx, `
		SELECT `+deploymentBaselineColumns+`
		FROM deployment_baselines db
		JOIN repositories r ON r.id = db.repository_id AND r.project_id = db.project_id
		WHERE db.id = $1
	`, id))
	if err != nil { return deploymentbaseline.Record{}, err }
	if err := tx.Commit(ctx); err != nil { return deploymentbaseline.Record{}, err }
	return item, nil
}

func (r *DeploymentBaselineRepository) List(ctx context.Context, filter deploymentbaseline.ListFilter) ([]deploymentbaseline.Record, error) {
	rows, err := r.db.Query(ctx, `
		SELECT `+deploymentBaselineColumns+`
		FROM deployment_baselines db
		JOIN repositories r ON r.id = db.repository_id AND r.project_id = db.project_id
		WHERE db.project_id = $1
		  AND ($2 = '' OR db.repository_id::text = $2)
		  AND ($3 = '' OR db.environment = $3)
		ORDER BY db.created_at DESC, db.id DESC
		LIMIT $4 OFFSET $5
	`, filter.ProjectID, filter.RepositoryID, filter.Environment, filter.Limit, filter.Offset)
	if err != nil { return nil, err }
	defer rows.Close()
	items := make([]deploymentbaseline.Record, 0)
	for rows.Next() {
		item, err := scanDeploymentBaseline(rows)
		if err != nil { return nil, err }
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *DeploymentBaselineRepository) Latest(ctx context.Context, projectID, repositoryID, environment string) (deploymentbaseline.Record, error) {
	item, err := scanDeploymentBaseline(r.db.QueryRow(ctx, `
		SELECT `+deploymentBaselineColumns+`
		FROM deployment_baselines db
		JOIN repositories r ON r.id = db.repository_id AND r.project_id = db.project_id
		WHERE db.project_id = $1 AND db.repository_id = $2 AND db.environment = $3
		ORDER BY db.created_at DESC, db.id DESC
		LIMIT 1
	`, projectID, repositoryID, environment))
	if errors.Is(err, pgx.ErrNoRows) { return deploymentbaseline.Record{}, deploymentbaseline.ErrNotFound }
	return item, err
}
