package postgres

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/goldensnapshot"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/investigation"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/investigationevent"
)

type GoldenCaseEvaluationSnapshotRepository struct { db *pgxpool.Pool }

func NewGoldenCaseEvaluationSnapshotRepository(db *pgxpool.Pool) *GoldenCaseEvaluationSnapshotRepository {
	return &GoldenCaseEvaluationSnapshotRepository{db: db}
}

func (r *GoldenCaseEvaluationSnapshotRepository) Record(ctx context.Context, input goldensnapshot.CreateInput) (goldensnapshot.Snapshot, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil { return goldensnapshot.Snapshot{}, err }
	defer tx.Rollback(ctx)

	var projectID string
	if err := tx.QueryRow(ctx, "SELECT project_id::text FROM investigations WHERE id=$1 FOR UPDATE", input.InvestigationID).Scan(&projectID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) { return goldensnapshot.Snapshot{}, investigation.ErrNotFound }
		return goldensnapshot.Snapshot{}, err
	}
	assessmentJSON, err := json.Marshal(input.AssessmentRevisions)
	if err != nil { return goldensnapshot.Snapshot{}, err }
	evidenceJSON, err := json.Marshal(input.EvidenceFingerprints)
	if err != nil { return goldensnapshot.Snapshot{}, err }

	item := goldensnapshot.Snapshot{
		InvestigationID: input.InvestigationID,
		ProjectID: projectID,
		CaseID: input.CaseID,
		SchemaVersion: goldensnapshot.SnapshotSchemaVersion,
		ManifestVersion: input.ManifestVersion,
		ManifestSHA256: input.ManifestSHA256,
		EvaluatorVersion: input.EvaluatorVersion,
		InputSHA256: input.InputHash,
		SnapshotSHA256: input.SnapshotHash,
		EvaluationStatus: input.EvaluationStatus,
		InputSnapshot: append(json.RawMessage(nil), input.InputSnapshot...),
		EvaluationSnapshot: append(json.RawMessage(nil), input.EvaluationSnapshot...),
		AssessmentRevisions: input.AssessmentRevisions,
		EvidenceFingerprints: input.EvidenceFingerprints,
		ActorSubject: input.ActorSubject,
		RequestID: input.RequestID,
	}

	err = tx.QueryRow(ctx,
		"INSERT INTO golden_case_evaluation_snapshots "+
		"(investigation_id, project_id, case_id, schema_version, manifest_version, manifest_sha256, evaluator_version, "+
		"input_sha256, snapshot_sha256, evaluation_status, input_snapshot, evaluation_snapshot, assessment_revisions, evidence_fingerprints, actor_subject, request_id) "+
		"VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16) "+
		"RETURNING id::text, created_at::text",
		input.InvestigationID, projectID, input.CaseID, item.SchemaVersion, input.ManifestVersion,
		input.ManifestSHA256, input.EvaluatorVersion, input.InputHash, input.SnapshotHash, input.EvaluationStatus,
		string(input.InputSnapshot), string(input.EvaluationSnapshot), assessmentJSON, evidenceJSON,
		input.ActorSubject, input.RequestID,
	).Scan(&item.ID, &item.CreatedAt)
	if err != nil { return goldensnapshot.Snapshot{}, err }

	payload, err := json.Marshal(map[string]any{
		"snapshot_id": item.ID,
		"case_id": item.CaseID,
		"schema_version": item.SchemaVersion,
		"manifest_version": item.ManifestVersion,
		"manifest_sha256": item.ManifestSHA256,
		"evaluator_version": item.EvaluatorVersion,
		"evaluation_status": item.EvaluationStatus,
		"input_sha256": item.InputSHA256,
		"snapshot_sha256": item.SnapshotSHA256,
		"assessment_revision_count": len(item.AssessmentRevisions),
		"evidence_fingerprint_count": len(item.EvidenceFingerprints),
	})
	if err != nil { return goldensnapshot.Snapshot{}, err }
	if _, err := appendInvestigationEventTx(ctx, tx, input.InvestigationID,
		investigationevent.EventGoldenCaseEvaluationSnapshotted,
		investigationevent.ActorAuthenticatedPrincipal, input.ActorSubject,
		input.RequestID, item.ID, payload); err != nil {
		return goldensnapshot.Snapshot{}, err
	}
	if err := tx.Commit(ctx); err != nil { return goldensnapshot.Snapshot{}, err }
	return item, nil
}

func (r *GoldenCaseEvaluationSnapshotRepository) ListLatest(ctx context.Context, investigationID, caseID string, limit int) ([]goldensnapshot.Summary, error) {
	rows, err := r.db.Query(ctx,
		"SELECT id::text, investigation_id::text, case_id, schema_version, manifest_version, manifest_sha256, evaluator_version, "+
		"input_sha256, snapshot_sha256, evaluation_status, actor_subject, created_at::text "+
		"FROM golden_case_evaluation_snapshots WHERE investigation_id=$1 AND case_id=$2 "+
		"ORDER BY created_at DESC, id DESC LIMIT $3",
		investigationID, caseID, limit)
	if err != nil { return nil, err }
	defer rows.Close()
	items := make([]goldensnapshot.Summary, 0)
	for rows.Next() {
		var item goldensnapshot.Summary
		if err := rows.Scan(&item.ID, &item.InvestigationID, &item.CaseID, &item.SchemaVersion,
			&item.ManifestVersion, &item.ManifestSHA256, &item.EvaluatorVersion,
			&item.InputSHA256, &item.SnapshotSHA256, &item.EvaluationStatus,
			&item.ActorSubject, &item.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *GoldenCaseEvaluationSnapshotRepository) GetByID(ctx context.Context, investigationID, snapshotID string) (goldensnapshot.Snapshot, error) {
	var item goldensnapshot.Snapshot
	var inputSnapshot, evaluationSnapshot, assessmentJSON, evidenceJSON []byte
	err := r.db.QueryRow(ctx,
		"SELECT id::text, investigation_id::text, project_id::text, case_id, schema_version, manifest_version, manifest_sha256, "+
		"evaluator_version, input_sha256, snapshot_sha256, evaluation_status, input_snapshot, evaluation_snapshot, assessment_revisions, "+
		"evidence_fingerprints, actor_subject, request_id, created_at::text "+
		"FROM golden_case_evaluation_snapshots WHERE investigation_id=$1 AND id=$2",
		investigationID, snapshotID,
	).Scan(&item.ID, &item.InvestigationID, &item.ProjectID, &item.CaseID, &item.SchemaVersion,
		&item.ManifestVersion, &item.ManifestSHA256, &item.EvaluatorVersion, &item.InputSHA256,
		&item.SnapshotSHA256, &item.EvaluationStatus, &inputSnapshot, &evaluationSnapshot,
		&assessmentJSON, &evidenceJSON, &item.ActorSubject, &item.RequestID, &item.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) { return goldensnapshot.Snapshot{}, goldensnapshot.ErrNotFound }
	if err != nil { return goldensnapshot.Snapshot{}, err }
	item.InputSnapshot = append(json.RawMessage(nil), inputSnapshot...)
	item.EvaluationSnapshot = append(json.RawMessage(nil), evaluationSnapshot...)
	if err := json.Unmarshal(assessmentJSON, &item.AssessmentRevisions); err != nil { return goldensnapshot.Snapshot{}, err }
	if err := json.Unmarshal(evidenceJSON, &item.EvidenceFingerprints); err != nil { return goldensnapshot.Snapshot{}, err }
	if item.AssessmentRevisions == nil { item.AssessmentRevisions = []goldensnapshot.AssessmentRevision{} }
	if item.EvidenceFingerprints == nil { item.EvidenceFingerprints = []goldensnapshot.EvidenceFingerprint{} }
	return item, nil
}

var _ goldensnapshot.Repository = (*GoldenCaseEvaluationSnapshotRepository)(nil)
