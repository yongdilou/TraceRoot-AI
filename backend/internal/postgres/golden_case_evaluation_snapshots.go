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


func (r *GoldenCaseEvaluationSnapshotRepository) RecordReevaluation(ctx context.Context, input goldensnapshot.ReevaluationCreateInput) (goldensnapshot.Reevaluation, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil { return goldensnapshot.Reevaluation{}, err }
	defer tx.Rollback(ctx)

	var projectID string
	if err := tx.QueryRow(ctx, "SELECT project_id::text FROM investigations WHERE id=$1 FOR UPDATE", input.InvestigationID).Scan(&projectID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) { return goldensnapshot.Reevaluation{}, investigation.ErrNotFound }
		return goldensnapshot.Reevaluation{}, err
	}
	if projectID != input.ProjectID { return goldensnapshot.Reevaluation{}, investigation.ErrNotFound }

	var sourceDigest string
	if err := tx.QueryRow(ctx,
		"SELECT snapshot_sha256 FROM golden_case_evaluation_snapshots "+
		"WHERE id=$1 AND investigation_id=$2 AND project_id=$3 FOR SHARE",
		input.SnapshotID, input.InvestigationID, input.ProjectID,
	).Scan(&sourceDigest); err != nil {
		if errors.Is(err, pgx.ErrNoRows) { return goldensnapshot.Reevaluation{}, goldensnapshot.ErrNotFound }
		return goldensnapshot.Reevaluation{}, err
	}
	if sourceDigest != input.SourceSnapshotSHA256 {
		return goldensnapshot.Reevaluation{}, goldensnapshot.ErrSnapshotIntegrity
	}

	item := goldensnapshot.Reevaluation{
		InvestigationID: input.InvestigationID,
		ProjectID: input.ProjectID,
		SnapshotID: input.SnapshotID,
		SourceSnapshotSHA256: input.SourceSnapshotSHA256,
		ManifestSHA256: input.ManifestSHA256,
		EvaluatorVersion: input.EvaluatorVersion,
		EvaluationStatus: input.EvaluationStatus,
		EvaluationResult: append(json.RawMessage(nil), input.EvaluationResult...),
		ResultSHA256: input.ResultSHA256,
		Reason: input.Reason,
		ActorSubject: input.ActorSubject,
		RequestID: input.RequestID,
	}
	if err := tx.QueryRow(ctx,
		"INSERT INTO golden_case_evaluation_reevaluations "+
		"(investigation_id, project_id, snapshot_id, source_snapshot_sha256, manifest_sha256, evaluator_version, "+
		"evaluation_status, result_sha256, evaluation_result, reason, actor_subject, request_id) "+
		"VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12) RETURNING id::text, created_at::text",
		input.InvestigationID, input.ProjectID, input.SnapshotID, input.SourceSnapshotSHA256,
		input.ManifestSHA256, input.EvaluatorVersion, input.EvaluationStatus, input.ResultSHA256,
		string(input.EvaluationResult), input.Reason, input.ActorSubject, input.RequestID,
	).Scan(&item.ID, &item.CreatedAt); err != nil {
		return goldensnapshot.Reevaluation{}, err
	}

	payload, err := json.Marshal(map[string]any{
		"reevaluation_id": item.ID,
		"snapshot_id": item.SnapshotID,
		"source_snapshot_sha256": item.SourceSnapshotSHA256,
		"manifest_sha256": item.ManifestSHA256,
		"evaluator_version": item.EvaluatorVersion,
		"evaluation_status": item.EvaluationStatus,
		"result_sha256": item.ResultSHA256,
	})
	if err != nil { return goldensnapshot.Reevaluation{}, err }
	if _, err := appendInvestigationEventTx(ctx, tx, input.InvestigationID,
		investigationevent.EventGoldenCaseSnapshotReevaluated,
		investigationevent.ActorAuthenticatedPrincipal, input.ActorSubject,
		input.RequestID, item.ID, payload); err != nil {
		return goldensnapshot.Reevaluation{}, err
	}
	if err := tx.Commit(ctx); err != nil { return goldensnapshot.Reevaluation{}, err }
	return item, nil
}

func (r *GoldenCaseEvaluationSnapshotRepository) ListReevaluations(ctx context.Context, investigationID, snapshotID string, limit int) ([]goldensnapshot.Reevaluation, error) {
	rows, err := r.db.Query(ctx,
		"SELECT id::text, investigation_id::text, project_id::text, snapshot_id::text, source_snapshot_sha256, "+
		"manifest_sha256, evaluator_version, evaluation_status, result_sha256, evaluation_result, reason, "+
		"actor_subject, request_id, created_at::text "+
		"FROM golden_case_evaluation_reevaluations "+
		"WHERE investigation_id=$1 AND snapshot_id=$2 "+
		"ORDER BY created_at DESC, id DESC LIMIT $3",
		investigationID, snapshotID, limit)
	if err != nil { return nil, err }
	defer rows.Close()
	items := make([]goldensnapshot.Reevaluation, 0)
	for rows.Next() {
		var item goldensnapshot.Reevaluation
		var evaluationResult []byte
		if err := rows.Scan(&item.ID, &item.InvestigationID, &item.ProjectID, &item.SnapshotID,
			&item.SourceSnapshotSHA256, &item.ManifestSHA256, &item.EvaluatorVersion,
			&item.EvaluationStatus, &item.ResultSHA256, &evaluationResult, &item.Reason,
			&item.ActorSubject, &item.RequestID, &item.CreatedAt); err != nil {
			return nil, err
		}
		item.EvaluationResult = append(json.RawMessage(nil), evaluationResult...)
		items = append(items, item)
	}
	return items, rows.Err()
}

var _ goldensnapshot.ReevaluationRepository = (*GoldenCaseEvaluationSnapshotRepository)(nil)
