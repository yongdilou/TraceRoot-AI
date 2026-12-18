package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/investigation"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/investigationevent"
)

const hypothesisSelect = "SELECT id::text, investigation_id::text, project_id::text, statement, status, expected_if_true, expected_if_false, falsification_conditions, alternative_explanations, created_at::text FROM hypotheses "

func (r *InvestigationRepository) CreateHypothesis(ctx context.Context, investigationID string, input investigation.CreateHypothesisInput) (investigation.Hypothesis, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil { return investigation.Hypothesis{}, err }
	defer tx.Rollback(ctx)

	var projectID string
	if err := tx.QueryRow(ctx, "SELECT project_id::text FROM investigations WHERE id = $1 FOR UPDATE", investigationID).Scan(&projectID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) { return investigation.Hypothesis{}, investigation.ErrNotFound }
		return investigation.Hypothesis{}, err
	}
	falsification, err := json.Marshal(input.FalsificationConditions)
	if err != nil { return investigation.Hypothesis{}, err }
	alternatives, err := json.Marshal(input.AlternativeExplanations)
	if err != nil { return investigation.Hypothesis{}, err }

	var item investigation.Hypothesis
	var status string
	var falsificationJSON, alternativesJSON []byte
	query := "INSERT INTO hypotheses (investigation_id, project_id, statement, expected_if_true, expected_if_false, falsification_conditions, alternative_explanations) " +
		"VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING id::text, investigation_id::text, project_id::text, statement, status, expected_if_true, expected_if_false, falsification_conditions, alternative_explanations, created_at::text"
	err = tx.QueryRow(ctx, query, investigationID, projectID, input.Statement, input.ExpectedIfTrue, input.ExpectedIfFalse, falsification, alternatives).Scan(
		&item.ID, &item.InvestigationID, &item.ProjectID, &item.Statement, &status,
		&item.ExpectedIfTrue, &item.ExpectedIfFalse, &falsificationJSON, &alternativesJSON, &item.CreatedAt,
	)
	if err != nil { return investigation.Hypothesis{}, err }
	item.Status = investigation.HypothesisStatus(status)
	if err := json.Unmarshal(falsificationJSON, &item.FalsificationConditions); err != nil { return investigation.Hypothesis{}, fmt.Errorf("decode falsification conditions: %w", err) }
	if err := json.Unmarshal(alternativesJSON, &item.AlternativeExplanations); err != nil { return investigation.Hypothesis{}, fmt.Errorf("decode alternative explanations: %w", err) }

	payload, err := json.Marshal(map[string]any{
		"hypothesis_id": item.ID, "statement": item.Statement, "status": item.Status,
		"expected_if_true": item.ExpectedIfTrue, "expected_if_false": item.ExpectedIfFalse,
		"falsification_conditions": item.FalsificationConditions, "alternative_explanations": item.AlternativeExplanations,
	})
	if err != nil { return investigation.Hypothesis{}, err }
	if _, err := appendInvestigationEventTx(ctx, tx, investigationID,
		investigationevent.EventHypothesisCreated, investigationevent.ActorAnonymous, "",
		input.RequestID, investigationID, payload); err != nil { return investigation.Hypothesis{}, err }
	if err := tx.Commit(ctx); err != nil { return investigation.Hypothesis{}, err }
	return item, nil
}

func (r *InvestigationRepository) AttachHypothesisEvidence(ctx context.Context, investigationID, hypothesisID string, input investigation.AttachEvidenceInput) (investigation.HypothesisEvidence, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil { return investigation.HypothesisEvidence{}, err }
	defer tx.Rollback(ctx)

	var projectID string
	if err := tx.QueryRow(ctx, "SELECT project_id::text FROM investigations WHERE id = $1 FOR UPDATE", investigationID).Scan(&projectID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) { return investigation.HypothesisEvidence{}, investigation.ErrNotFound }
		return investigation.HypothesisEvidence{}, err
	}
	var exists bool
	if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM hypotheses WHERE id = $1 AND investigation_id = $2 AND project_id = $3)", hypothesisID, investigationID, projectID).Scan(&exists); err != nil { return investigation.HypothesisEvidence{}, err }
	if !exists { return investigation.HypothesisEvidence{}, investigation.ErrHypothesisNotFound }
	if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM evidence WHERE id = $1 AND project_id = $2)", input.EvidenceID, projectID).Scan(&exists); err != nil { return investigation.HypothesisEvidence{}, err }
	if !exists { return investigation.HypothesisEvidence{}, investigation.ErrEvidenceNotFound }

	tag, err := tx.Exec(ctx,
		"INSERT INTO hypothesis_evidence (hypothesis_id, evidence_id, project_id, relation_type, rationale, assessed_by_type, assessed_by, assessment_version) "+
			"VALUES ($1,$2,$3,$4,$5,'ANONYMOUS','', 'manual-api-v1') ON CONFLICT (hypothesis_id, evidence_id, relation_type) DO NOTHING",
		hypothesisID, input.EvidenceID, projectID, string(input.RelationType), input.Rationale)
	if err != nil { return investigation.HypothesisEvidence{}, err }
	created := tag.RowsAffected() == 1

	var item investigation.HypothesisEvidence
	var taintJSON []byte
	err = tx.QueryRow(ctx,
		"SELECT he.hypothesis_id::text, he.evidence_id::text, he.relation_type, he.rationale, he.assessed_by_type, he.assessment_version, "+
			"e.evidence_type, e.content_hash, e.lifecycle_status, e.taint_labels, he.created_at::text "+
			"FROM hypothesis_evidence he JOIN evidence e ON e.id = he.evidence_id AND e.project_id = he.project_id "+
			"WHERE he.hypothesis_id = $1 AND he.evidence_id = $2 AND he.relation_type = $3",
		hypothesisID, input.EvidenceID, string(input.RelationType)).Scan(
		&item.HypothesisID, &item.EvidenceID, &item.RelationType, &item.Rationale,
		&item.AssessedByType, &item.AssessmentVersion, &item.EvidenceType, &item.ContentHash,
		&item.LifecycleStatus, &taintJSON, &item.CreatedAt)
	if err != nil { return investigation.HypothesisEvidence{}, err }
	if err := json.Unmarshal(taintJSON, &item.TaintLabels); err != nil { return investigation.HypothesisEvidence{}, fmt.Errorf("decode evidence taint labels: %w", err) }
	if item.TaintLabels == nil { item.TaintLabels = []string{} }

	if created {
		payload, marshalErr := json.Marshal(map[string]string{
			"hypothesis_id": hypothesisID, "evidence_id": input.EvidenceID,
			"relation_type": string(input.RelationType), "assessment_version": item.AssessmentVersion,
		})
		if marshalErr != nil { return investigation.HypothesisEvidence{}, marshalErr }
		if _, err := appendInvestigationEventTx(ctx, tx, investigationID,
			investigationevent.EventEvidenceAttached, investigationevent.ActorAnonymous, "",
			input.RequestID, investigationID, payload); err != nil { return investigation.HypothesisEvidence{}, err }
	}
	if err := tx.Commit(ctx); err != nil { return investigation.HypothesisEvidence{}, err }
	return item, nil
}

func (r *InvestigationRepository) UpdateHypothesisStatus(ctx context.Context, investigationID, hypothesisID string, next investigation.HypothesisStatus, requestID string) (investigation.Hypothesis, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil { return investigation.Hypothesis{}, err }
	defer tx.Rollback(ctx)

	var projectID string
	if err := tx.QueryRow(ctx, "SELECT project_id::text FROM investigations WHERE id = $1 FOR UPDATE", investigationID).Scan(&projectID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) { return investigation.Hypothesis{}, investigation.ErrNotFound }
		return investigation.Hypothesis{}, err
	}
	var current investigation.HypothesisStatus
	if err := tx.QueryRow(ctx, "SELECT status FROM hypotheses WHERE id = $1 AND investigation_id = $2 AND project_id = $3 FOR UPDATE", hypothesisID, investigationID, projectID).Scan(&current); err != nil {
		if errors.Is(err, pgx.ErrNoRows) { return investigation.Hypothesis{}, investigation.ErrHypothesisNotFound }
		return investigation.Hypothesis{}, err
	}
	if !investigation.CanTransitionHypothesisStatus(current, next) { return investigation.Hypothesis{}, investigation.ErrInvalidTransition }

	if next == investigation.HypothesisSupported || next == investigation.HypothesisRefuted || next == investigation.HypothesisWeakened {
		var supporting, contradicting int
		err := tx.QueryRow(ctx,
			"SELECT COUNT(*) FILTER (WHERE he.relation_type = 'SUPPORTS'), COUNT(*) FILTER (WHERE he.relation_type = 'CONTRADICTS') "+
				"FROM hypothesis_evidence he JOIN evidence e ON e.id = he.evidence_id AND e.project_id = he.project_id "+
				"WHERE he.hypothesis_id = $1 AND he.project_id = $2 AND e.lifecycle_status = 'ACTIVE'",
			hypothesisID, projectID).Scan(&supporting, &contradicting)
		if err != nil { return investigation.Hypothesis{}, err }
		if err := investigation.ValidateHypothesisEvidenceForStatus(next, supporting, contradicting); err != nil {
			return investigation.Hypothesis{}, err
		}
	}

	var item investigation.Hypothesis
	var status string
	var falsificationJSON, alternativesJSON []byte
	err = tx.QueryRow(ctx,
		"UPDATE hypotheses SET status = $1 WHERE id = $2 AND investigation_id = $3 AND project_id = $4 "+
			"RETURNING id::text, investigation_id::text, project_id::text, statement, status, expected_if_true, expected_if_false, falsification_conditions, alternative_explanations, created_at::text",
		string(next), hypothesisID, investigationID, projectID).Scan(
		&item.ID, &item.InvestigationID, &item.ProjectID, &item.Statement, &status,
		&item.ExpectedIfTrue, &item.ExpectedIfFalse, &falsificationJSON, &alternativesJSON, &item.CreatedAt)
	if err != nil { return investigation.Hypothesis{}, err }
	item.Status = investigation.HypothesisStatus(status)
	if err := json.Unmarshal(falsificationJSON, &item.FalsificationConditions); err != nil { return investigation.Hypothesis{}, err }
	if err := json.Unmarshal(alternativesJSON, &item.AlternativeExplanations); err != nil { return investigation.Hypothesis{}, err }

	payload, err := json.Marshal(map[string]string{
		"hypothesis_id": hypothesisID, "previous_status": string(current), "status": string(next),
	})
	if err != nil { return investigation.Hypothesis{}, err }
	if _, err := appendInvestigationEventTx(ctx, tx, investigationID,
		investigationevent.EventHypothesisStatus, investigationevent.ActorAnonymous, "",
		requestID, investigationID, payload); err != nil { return investigation.Hypothesis{}, err }
	if err := tx.Commit(ctx); err != nil { return investigation.Hypothesis{}, err }
	return item, nil
}

func (r *InvestigationRepository) ListHypotheses(ctx context.Context, investigationID string) ([]investigation.Hypothesis, error) {
	var exists bool
	if err := r.db.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM investigations WHERE id = $1)", investigationID).Scan(&exists); err != nil { return nil, err }
	if !exists { return nil, investigation.ErrNotFound }
	rows, err := r.db.Query(ctx, hypothesisSelect+"WHERE investigation_id = $1 ORDER BY created_at, id LIMIT 101", investigationID)
	if err != nil { return nil, err }
	defer rows.Close()
	items := make([]investigation.Hypothesis, 0)
	for rows.Next() {
		item, scanErr := scanHypothesis(rows)
		if scanErr != nil { return nil, scanErr }
		items = append(items, item)
	}
	if err := rows.Err(); err != nil { return nil, err }
	return items, nil
}

func (r *InvestigationRepository) ListHypothesisEvidence(ctx context.Context, investigationID, hypothesisID string) ([]investigation.HypothesisEvidence, error) {
	var exists bool
	if err := r.db.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM hypotheses WHERE id = $1 AND investigation_id = $2)", hypothesisID, investigationID).Scan(&exists); err != nil { return nil, err }
	if !exists { return nil, investigation.ErrHypothesisNotFound }
	rows, err := r.db.Query(ctx,
		"SELECT he.hypothesis_id::text, he.evidence_id::text, he.relation_type, he.rationale, he.assessed_by_type, he.assessment_version, "+
			"e.evidence_type, e.content_hash, e.lifecycle_status, e.taint_labels, he.created_at::text "+
			"FROM hypothesis_evidence he JOIN evidence e ON e.id = he.evidence_id AND e.project_id = he.project_id "+
			"JOIN hypotheses h ON h.id = he.hypothesis_id AND h.project_id = he.project_id "+
			"WHERE he.hypothesis_id = $1 AND h.investigation_id = $2 ORDER BY he.created_at, he.evidence_id, he.relation_type LIMIT 201",
		hypothesisID, investigationID)
	if err != nil { return nil, err }
	defer rows.Close()
	items := make([]investigation.HypothesisEvidence, 0)
	for rows.Next() {
		var item investigation.HypothesisEvidence
		var taintJSON []byte
		if err := rows.Scan(
			&item.HypothesisID, &item.EvidenceID, &item.RelationType, &item.Rationale,
			&item.AssessedByType, &item.AssessmentVersion, &item.EvidenceType, &item.ContentHash,
			&item.LifecycleStatus, &taintJSON, &item.CreatedAt); err != nil { return nil, err }
		if err := json.Unmarshal(taintJSON, &item.TaintLabels); err != nil { return nil, fmt.Errorf("decode evidence taint labels: %w", err) }
		if item.TaintLabels == nil { item.TaintLabels = []string{} }
		items = append(items, item)
	}
	if err := rows.Err(); err != nil { return nil, err }
	return items, nil
}

type hypothesisScanner interface { Scan(dest ...any) error }

func scanHypothesis(row hypothesisScanner) (investigation.Hypothesis, error) {
	var item investigation.Hypothesis
	var status string
	var falsificationJSON, alternativesJSON []byte
	if err := row.Scan(
		&item.ID, &item.InvestigationID, &item.ProjectID, &item.Statement, &status,
		&item.ExpectedIfTrue, &item.ExpectedIfFalse, &falsificationJSON, &alternativesJSON, &item.CreatedAt); err != nil {
		return investigation.Hypothesis{}, err
	}
	item.Status = investigation.HypothesisStatus(status)
	if err := json.Unmarshal(falsificationJSON, &item.FalsificationConditions); err != nil { return investigation.Hypothesis{}, err }
	if err := json.Unmarshal(alternativesJSON, &item.AlternativeExplanations); err != nil { return investigation.Hypothesis{}, err }
	if item.FalsificationConditions == nil { item.FalsificationConditions = []string{} }
	if item.AlternativeExplanations == nil { item.AlternativeExplanations = []string{} }
	return item, nil
}

var _ investigation.LifecycleRepository = (*InvestigationRepository)(nil)
