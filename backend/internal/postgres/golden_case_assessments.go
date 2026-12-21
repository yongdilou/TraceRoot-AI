package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/goldenassessment"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/investigation"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/investigationevent"
)

type GoldenCaseAssessmentRepository struct { db *pgxpool.Pool }

func NewGoldenCaseAssessmentRepository(db *pgxpool.Pool) *GoldenCaseAssessmentRepository {
	return &GoldenCaseAssessmentRepository{db: db}
}

func (r *GoldenCaseAssessmentRepository) Record(ctx context.Context, input goldenassessment.RecordInput) (goldenassessment.Assessment, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil { return goldenassessment.Assessment{}, err }
	defer tx.Rollback(ctx)

	var projectID string
	if err := tx.QueryRow(ctx, "SELECT project_id::text FROM investigations WHERE id = $1 FOR UPDATE", input.InvestigationID).Scan(&projectID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) { return goldenassessment.Assessment{}, investigation.ErrNotFound }
		return goldenassessment.Assessment{}, err
	}

	var previousID string
	var previousRevision int
	err = tx.QueryRow(ctx,
		"SELECT id::text, revision_no FROM golden_case_check_assessments "+
			"WHERE investigation_id = $1 AND case_id = $2 AND check_id = $3 "+
			"ORDER BY revision_no DESC LIMIT 1 FOR UPDATE",
		input.InvestigationID, input.CaseID, input.CheckID,
	).Scan(&previousID, &previousRevision)
	revision := 1
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return goldenassessment.Assessment{}, err
	}
	if err == nil {
		if input.SupersedesAssessmentID != previousID {
			return goldenassessment.Assessment{}, goldenassessment.ErrRevisionConflict
		}
		revision = previousRevision + 1
	} else if input.SupersedesAssessmentID != "" {
		return goldenassessment.Assessment{}, goldenassessment.ErrRevisionConflict
	}

	var item goldenassessment.Assessment
	var supersedes any
	if input.SupersedesAssessmentID != "" { supersedes = input.SupersedesAssessmentID }
	err = tx.QueryRow(ctx,
		"INSERT INTO golden_case_check_assessments "+
			"(investigation_id, project_id, case_id, check_id, revision_no, supersedes_assessment_id, status, rationale, actor_subject, request_id) "+
			"VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) "+
			"RETURNING id::text, investigation_id::text, project_id::text, case_id, check_id, revision_no, "+
			"COALESCE(supersedes_assessment_id::text,''), status, rationale, actor_subject, request_id, created_at::text",
		input.InvestigationID, projectID, input.CaseID, input.CheckID, revision, supersedes,
		string(input.Status), input.Rationale, input.ActorSubject, input.RequestID,
	).Scan(&item.ID, &item.InvestigationID, &item.ProjectID, &item.CaseID, &item.CheckID,
		&item.RevisionNo, &item.SupersedesAssessmentID, &item.Status, &item.Rationale,
		&item.ActorSubject, &item.RequestID, &item.CreatedAt)
	if err != nil { return goldenassessment.Assessment{}, err }

	item.Evidence = make([]goldenassessment.EvidenceLink, 0, len(input.Evidence))
	evidenceIDs := make([]string, 0, len(input.Evidence))
	for _, link := range input.Evidence {
		var metadata goldenassessment.EvidenceLink
		var locatorJSON, taintJSON []byte
		err := tx.QueryRow(ctx,
			"SELECT evidence_type, source_locator, COALESCE(source_version,''), content_hash, lifecycle_status, taint_labels "+
				"FROM evidence WHERE id = $1 AND project_id = $2 FOR SHARE",
			link.EvidenceID, projectID,
		).Scan(&metadata.EvidenceType, &locatorJSON, &metadata.SourceVersion, &metadata.ContentHash,
			&metadata.LifecycleStatus, &taintJSON)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) { return goldenassessment.Assessment{}, goldenassessment.ErrNotFound }
			return goldenassessment.Assessment{}, err
		}
		if metadata.LifecycleStatus != "ACTIVE" {
			return goldenassessment.Assessment{}, goldenassessment.ErrInvalidInput
		}
		if err := json.Unmarshal(taintJSON, &metadata.TaintLabels); err != nil {
			return goldenassessment.Assessment{}, fmt.Errorf("decode evidence taint labels: %w", err)
		}
		if metadata.TaintLabels == nil { metadata.TaintLabels = []string{} }
		metadata.AssessmentID = item.ID
		metadata.EvidenceID = link.EvidenceID
		metadata.RelationType = link.RelationType
		metadata.Rationale = link.Rationale
		metadata.SourceLocator = append([]byte(nil), locatorJSON...)
		_, err = tx.Exec(ctx,
			"INSERT INTO golden_case_check_assessment_evidence (assessment_id, project_id, evidence_id, relation_type, rationale) "+
				"VALUES ($1,$2,$3,$4,$5)",
			item.ID, projectID, link.EvidenceID, string(link.RelationType), link.Rationale)
		if err != nil { return goldenassessment.Assessment{}, err }
		var createdAt string
		if err := tx.QueryRow(ctx,
			"SELECT created_at::text FROM golden_case_check_assessment_evidence WHERE assessment_id = $1 AND evidence_id = $2",
			item.ID, link.EvidenceID,
		).Scan(&createdAt); err != nil { return goldenassessment.Assessment{}, err }
		metadata.CreatedAt = createdAt
		item.Evidence = append(item.Evidence, metadata)
		evidenceIDs = append(evidenceIDs, link.EvidenceID)
	}

	payload, err := json.Marshal(map[string]any{
		"assessment_id": item.ID,
		"case_id": item.CaseID,
		"check_id": item.CheckID,
		"revision_no": item.RevisionNo,
		"supersedes_assessment_id": item.SupersedesAssessmentID,
		"status": item.Status,
		"rationale": item.Rationale,
		"evidence_ids": evidenceIDs,
	})
	if err != nil { return goldenassessment.Assessment{}, err }
	if _, err := appendInvestigationEventTx(ctx, tx, input.InvestigationID,
		investigationevent.EventGoldenCaseCheckAssessed,
		investigationevent.ActorAuthenticatedPrincipal, input.ActorSubject,
		input.RequestID, item.ID, payload); err != nil {
		return goldenassessment.Assessment{}, err
	}

	if err := tx.Commit(ctx); err != nil { return goldenassessment.Assessment{}, err }
	return item, nil
}

func (r *GoldenCaseAssessmentRepository) ListLatest(ctx context.Context, investigationID, caseID string) ([]goldenassessment.Assessment, error) {
	rows, err := r.db.Query(ctx,
		"SELECT a.id::text, a.investigation_id::text, a.project_id::text, a.case_id, a.check_id, a.revision_no, "+
			"COALESCE(a.supersedes_assessment_id::text,''), a.status, a.rationale, a.actor_subject, a.request_id, a.created_at::text "+
			"FROM golden_case_check_assessments a "+
			"WHERE a.investigation_id = $1 AND a.case_id = $2 "+
			"AND a.revision_no = (SELECT MAX(latest.revision_no) FROM golden_case_check_assessments latest "+
			"WHERE latest.investigation_id = a.investigation_id AND latest.case_id = a.case_id AND latest.check_id = a.check_id) "+
			"ORDER BY a.check_id LIMIT 100",
		investigationID, caseID)
	if err != nil { return nil, err }
	defer rows.Close()

	items := make([]goldenassessment.Assessment, 0)
	for rows.Next() {
		var item goldenassessment.Assessment
		var status string
		if err := rows.Scan(&item.ID, &item.InvestigationID, &item.ProjectID, &item.CaseID, &item.CheckID,
			&item.RevisionNo, &item.SupersedesAssessmentID, &status, &item.Rationale,
			&item.ActorSubject, &item.RequestID, &item.CreatedAt); err != nil {
			return nil, err
		}
		item.Status = goldenassessment.Status(status)
		evidence, err := r.listAssessmentEvidence(ctx, item.ID, item.ProjectID)
		if err != nil { return nil, err }
		item.Evidence = evidence
		items = append(items, item)
	}
	if err := rows.Err(); err != nil { return nil, err }
	return items, nil
}

func (r *GoldenCaseAssessmentRepository) listAssessmentEvidence(ctx context.Context, assessmentID, projectID string) ([]goldenassessment.EvidenceLink, error) {
	rows, err := r.db.Query(ctx,
		"SELECT ae.assessment_id::text, ae.evidence_id::text, ae.relation_type, ae.rationale, "+
			"e.evidence_type, e.source_locator, COALESCE(e.source_version,''), e.content_hash, e.lifecycle_status, e.taint_labels, "+
			"ae.created_at::text "+
			"FROM golden_case_check_assessment_evidence ae "+
			"JOIN evidence e ON e.id = ae.evidence_id AND e.project_id = ae.project_id "+
			"WHERE ae.assessment_id = $1 AND ae.project_id = $2 ORDER BY ae.created_at, ae.evidence_id",
		assessmentID, projectID)
	if err != nil { return nil, err }
	defer rows.Close()

	items := make([]goldenassessment.EvidenceLink, 0)
	for rows.Next() {
		var item goldenassessment.EvidenceLink
		var relation string
		var locatorJSON, taintJSON []byte
		if err := rows.Scan(&item.AssessmentID, &item.EvidenceID, &relation, &item.Rationale,
			&item.EvidenceType, &locatorJSON, &item.SourceVersion, &item.ContentHash,
			&item.LifecycleStatus, &taintJSON, &item.CreatedAt); err != nil {
			return nil, err
		}
		item.RelationType = goldenassessment.EvidenceRelation(relation)
		item.SourceLocator = append([]byte(nil), locatorJSON...)
		if err := json.Unmarshal(taintJSON, &item.TaintLabels); err != nil {
			return nil, fmt.Errorf("decode assessment evidence taint labels: %w", err)
		}
		if item.TaintLabels == nil { item.TaintLabels = []string{} }
		items = append(items, item)
	}
	if err := rows.Err(); err != nil { return nil, err }
	return items, nil
}

var _ goldenassessment.Repository = (*GoldenCaseAssessmentRepository)(nil)
