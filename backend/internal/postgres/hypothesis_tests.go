package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/investigation"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/investigationevent"
)

const hypothesisTestSelect = "SELECT id::text, hypothesis_id::text, project_id::text, test_key, test_kind, proposition, expected_if_true, expected_if_false, result_status, method, result_note, performed_by_type, COALESCE(performed_at::text, ''), created_at::text FROM hypothesis_tests "

func (r *InvestigationRepository) CreateHypothesisTest(ctx context.Context, investigationID, hypothesisID string, input investigation.CreateHypothesisTestInput) (investigation.HypothesisTest, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return investigation.HypothesisTest{}, err
	}
	defer tx.Rollback(ctx)

	var projectID string
	if err := tx.QueryRow(ctx,
		"SELECT project_id::text FROM investigations WHERE id = $1 FOR UPDATE", investigationID,
	).Scan(&projectID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return investigation.HypothesisTest{}, investigation.ErrNotFound
		}
		return investigation.HypothesisTest{}, err
	}

	var hypothesisExists bool
	if err := tx.QueryRow(ctx,
		"SELECT EXISTS(SELECT 1 FROM hypotheses WHERE id = $1 AND investigation_id = $2 AND project_id = $3)",
		hypothesisID, investigationID, projectID,
	).Scan(&hypothesisExists); err != nil {
		return investigation.HypothesisTest{}, err
	}
	if !hypothesisExists {
		return investigation.HypothesisTest{}, investigation.ErrHypothesisNotFound
	}

	item, err := scanHypothesisTest(tx.QueryRow(ctx,
		"INSERT INTO hypothesis_tests (hypothesis_id, project_id, test_key, test_kind, proposition, expected_if_true, expected_if_false, method, performed_by_type, performed_by) "+
			"VALUES ($1,$2,$3,$4,$5,$6,$7,$8,'ANONYMOUS','') RETURNING "+
			"id::text, hypothesis_id::text, project_id::text, test_key, test_kind, proposition, expected_if_true, expected_if_false, result_status, method, result_note, performed_by_type, COALESCE(performed_at::text, ''), created_at::text",
		hypothesisID, projectID, input.TestKey, string(input.TestKind), input.Proposition,
		input.ExpectedIfTrue, input.ExpectedIfFalse, []byte(input.Method),
	))
	if err != nil {
		if isHypothesisTestUniqueViolation(err) {
			return investigation.HypothesisTest{}, investigation.ErrHypothesisTestConflict
		}
		return investigation.HypothesisTest{}, err
	}

	payload, err := json.Marshal(map[string]any{
		"hypothesis_id": hypothesisID,
		"test_id": item.ID,
		"test_key": item.TestKey,
		"test_kind": item.TestKind,
		"proposition": item.Proposition,
		"result_status": item.ResultStatus,
	})
	if err != nil {
		return investigation.HypothesisTest{}, err
	}
	if _, err := appendInvestigationEventTx(ctx, tx, investigationID,
		investigationevent.EventHypothesisTestCreated, investigationevent.ActorAnonymous, "",
		input.RequestID, item.ID, payload); err != nil {
		return investigation.HypothesisTest{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return investigation.HypothesisTest{}, err
	}
	return item, nil
}

func (r *InvestigationRepository) RecordHypothesisTestResult(ctx context.Context, investigationID, hypothesisID, testID string, input investigation.RecordHypothesisTestResultInput) (investigation.HypothesisTest, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return investigation.HypothesisTest{}, err
	}
	defer tx.Rollback(ctx)

	var projectID string
	if err := tx.QueryRow(ctx,
		"SELECT project_id::text FROM investigations WHERE id = $1 FOR UPDATE", investigationID,
	).Scan(&projectID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return investigation.HypothesisTest{}, investigation.ErrNotFound
		}
		return investigation.HypothesisTest{}, err
	}

	var current string
	if err := tx.QueryRow(ctx,
		"SELECT ht.result_status FROM hypothesis_tests ht "+
			"JOIN hypotheses h ON h.id = ht.hypothesis_id AND h.project_id = ht.project_id "+
			"WHERE ht.id = $1 AND ht.hypothesis_id = $2 AND ht.project_id = $3 AND h.investigation_id = $4 "+
			"FOR UPDATE OF ht",
		testID, hypothesisID, projectID, investigationID,
	).Scan(&current); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return investigation.HypothesisTest{}, investigation.ErrHypothesisTestNotFound
		}
		return investigation.HypothesisTest{}, err
	}
	if current != string(investigation.HypothesisTestNotRun) {
		return investigation.HypothesisTest{}, investigation.ErrHypothesisTestAlreadyRecorded
	}

	item, err := scanHypothesisTest(tx.QueryRow(ctx,
		"UPDATE hypothesis_tests SET result_status = $1, result_note = $2, performed_by_type = 'ANONYMOUS', performed_by = '', performed_at = now() "+
			"WHERE id = $3 AND hypothesis_id = $4 AND project_id = $5 RETURNING "+
			"id::text, hypothesis_id::text, project_id::text, test_key, test_kind, proposition, expected_if_true, expected_if_false, result_status, method, result_note, performed_by_type, COALESCE(performed_at::text, ''), created_at::text",
		string(input.ResultStatus), input.ResultNote, testID, hypothesisID, projectID,
	))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return investigation.HypothesisTest{}, investigation.ErrHypothesisTestNotFound
		}
		return investigation.HypothesisTest{}, err
	}

	payload, err := json.Marshal(map[string]any{
		"hypothesis_id": hypothesisID,
		"test_id": item.ID,
		"previous_result_status": current,
		"result_status": item.ResultStatus,
		"result_note": item.ResultNote,
		"performed_by_type": "ANONYMOUS",
	})
	if err != nil {
		return investigation.HypothesisTest{}, err
	}
	if _, err := appendInvestigationEventTx(ctx, tx, investigationID,
		investigationevent.EventHypothesisTestResultRecorded, investigationevent.ActorAnonymous, "",
		input.RequestID, item.ID, payload); err != nil {
		return investigation.HypothesisTest{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return investigation.HypothesisTest{}, err
	}
	return item, nil
}

func (r *InvestigationRepository) AttachHypothesisTestEvidence(ctx context.Context, investigationID, hypothesisID, testID string, input investigation.AttachHypothesisTestEvidenceInput) (investigation.HypothesisTestEvidence, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return investigation.HypothesisTestEvidence{}, err
	}
	defer tx.Rollback(ctx)

	var projectID string
	if err := tx.QueryRow(ctx,
		"SELECT project_id::text FROM investigations WHERE id = $1 FOR UPDATE", investigationID,
	).Scan(&projectID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return investigation.HypothesisTestEvidence{}, investigation.ErrNotFound
		}
		return investigation.HypothesisTestEvidence{}, err
	}

	var testExists bool
	if err := tx.QueryRow(ctx,
		"SELECT EXISTS(SELECT 1 FROM hypothesis_tests ht JOIN hypotheses h ON h.id = ht.hypothesis_id AND h.project_id = ht.project_id "+
			"WHERE ht.id = $1 AND ht.hypothesis_id = $2 AND h.investigation_id = $3 AND ht.project_id = $4)",
		testID, hypothesisID, investigationID, projectID,
	).Scan(&testExists); err != nil {
		return investigation.HypothesisTestEvidence{}, err
	}
	if !testExists {
		return investigation.HypothesisTestEvidence{}, investigation.ErrHypothesisTestNotFound
	}

	var evidenceType, contentHash, lifecycleStatus string
	var taintJSON []byte
	if err := tx.QueryRow(ctx,
		"SELECT evidence_type, content_hash, lifecycle_status, taint_labels FROM evidence WHERE id = $1 AND project_id = $2 FOR SHARE",
		input.EvidenceID, projectID,
	).Scan(&evidenceType, &contentHash, &lifecycleStatus, &taintJSON); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return investigation.HypothesisTestEvidence{}, investigation.ErrEvidenceNotFound
		}
		return investigation.HypothesisTestEvidence{}, err
	}
	if lifecycleStatus != "ACTIVE" {
		return investigation.HypothesisTestEvidence{}, investigation.ErrEvidenceNotActive
	}

	tag, err := tx.Exec(ctx,
		"INSERT INTO hypothesis_test_evidence (test_id, evidence_id, project_id, relation_type, rationale) "+
			"VALUES ($1,$2,$3,$4,$5) ON CONFLICT (test_id, evidence_id, relation_type) DO NOTHING",
		testID, input.EvidenceID, projectID, string(input.RelationType), input.Rationale,
	)
	if err != nil {
		return investigation.HypothesisTestEvidence{}, err
	}
	created := tag.RowsAffected() == 1

	var item investigation.HypothesisTestEvidence
	err = tx.QueryRow(ctx,
		"SELECT test_id::text, evidence_id::text, relation_type, rationale, created_at::text "+
			"FROM hypothesis_test_evidence WHERE test_id = $1 AND evidence_id = $2 AND relation_type = $3",
		testID, input.EvidenceID, string(input.RelationType),
	).Scan(&item.TestID, &item.EvidenceID, &item.RelationType, &item.Rationale, &item.CreatedAt)
	if err != nil {
		return investigation.HypothesisTestEvidence{}, err
	}
	item.EvidenceType = evidenceType
	item.ContentHash = contentHash
	item.LifecycleStatus = lifecycleStatus
	if err := json.Unmarshal(taintJSON, &item.TaintLabels); err != nil {
		return investigation.HypothesisTestEvidence{}, fmt.Errorf("decode evidence taint labels: %w", err)
	}
	if item.TaintLabels == nil {
		item.TaintLabels = []string{}
	}

	if created {
		payload, marshalErr := json.Marshal(map[string]any{
			"hypothesis_id": hypothesisID,
			"test_id": testID,
			"evidence_id": input.EvidenceID,
			"relation_type": input.RelationType,
			"rationale": input.Rationale,
		})
		if marshalErr != nil {
			return investigation.HypothesisTestEvidence{}, marshalErr
		}
		if _, err := appendInvestigationEventTx(ctx, tx, investigationID,
			investigationevent.EventHypothesisTestEvidenceAttached, investigationevent.ActorAnonymous, "",
			input.RequestID, testID, payload); err != nil {
			return investigation.HypothesisTestEvidence{}, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return investigation.HypothesisTestEvidence{}, err
	}
	return item, nil
}

func (r *InvestigationRepository) ListHypothesisTests(ctx context.Context, investigationID, hypothesisID string) ([]investigation.HypothesisTestDetail, error) {
	var exists bool
	if err := r.db.QueryRow(ctx,
		"SELECT EXISTS(SELECT 1 FROM hypotheses WHERE id = $1 AND investigation_id = $2)",
		hypothesisID, investigationID,
	).Scan(&exists); err != nil {
		return nil, err
	}
	if !exists {
		return nil, investigation.ErrHypothesisNotFound
	}

	rows, err := r.db.Query(ctx,
		hypothesisTestSelect+"WHERE hypothesis_id = $1 ORDER BY created_at, test_key LIMIT 101",
		hypothesisID,
	)
	if err != nil {
		return nil, err
	}
	tests := make([]investigation.HypothesisTest, 0)
	for rows.Next() {
		test, scanErr := scanHypothesisTest(rows)
		if scanErr != nil {
			rows.Close()
			return nil, scanErr
		}
		tests = append(tests, test)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	items := make([]investigation.HypothesisTestDetail, 0, len(tests))
	for _, test := range tests {
		evidence, evidenceErr := listHypothesisTestEvidence(ctx, r.db, test.ID, test.ProjectID)
		if evidenceErr != nil {
			return nil, evidenceErr
		}
		items = append(items, investigation.HypothesisTestDetail{
			HypothesisTest: test,
			Evidence: evidence,
		})
	}
	return items, nil
}

func listHypothesisTestEvidence(ctx context.Context, queryer interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}, testID, projectID string) ([]investigation.HypothesisTestEvidence, error) {
	rows, err := queryer.Query(ctx,
		"SELECT he.test_id::text, he.evidence_id::text, he.relation_type, he.rationale, "+
			"e.evidence_type, e.content_hash, e.lifecycle_status, e.taint_labels, he.created_at::text "+
			"FROM hypothesis_test_evidence he JOIN evidence e ON e.id = he.evidence_id AND e.project_id = he.project_id "+
			"WHERE he.test_id = $1 AND he.project_id = $2 ORDER BY he.created_at, he.evidence_id, he.relation_type LIMIT 201",
		testID, projectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]investigation.HypothesisTestEvidence, 0)
	for rows.Next() {
		var item investigation.HypothesisTestEvidence
		var relation string
		var taintJSON []byte
		if err := rows.Scan(&item.TestID, &item.EvidenceID, &relation, &item.Rationale, &item.EvidenceType,
			&item.ContentHash, &item.LifecycleStatus, &taintJSON, &item.CreatedAt); err != nil {
			return nil, err
		}
		item.RelationType = investigation.HypothesisTestEvidenceRelation(relation)
		if err := json.Unmarshal(taintJSON, &item.TaintLabels); err != nil {
			return nil, fmt.Errorf("decode evidence taint labels: %w", err)
		}
		if item.TaintLabels == nil {
			item.TaintLabels = []string{}
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

func scanHypothesisTest(row interface{ Scan(...any) error }) (investigation.HypothesisTest, error) {
	var item investigation.HypothesisTest
	var kind, status string
	var methodJSON []byte
	if err := row.Scan(
		&item.ID, &item.HypothesisID, &item.ProjectID, &item.TestKey, &kind, &item.Proposition,
		&item.ExpectedIfTrue, &item.ExpectedIfFalse, &status, &methodJSON, &item.ResultNote,
		&item.PerformedByType, &item.PerformedAt, &item.CreatedAt,
	); err != nil {
		return investigation.HypothesisTest{}, err
	}
	item.TestKind = investigation.HypothesisTestKind(kind)
	item.ResultStatus = investigation.HypothesisTestResultStatus(status)
	item.Method = json.RawMessage(methodJSON)
	return item, nil
}


func isHypothesisTestUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

var _ investigation.HypothesisTestRepository = (*InvestigationRepository)(nil)
