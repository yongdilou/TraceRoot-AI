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

	claimapp "github.com/yongdilou/TraceRoot-AI/backend/internal/claim"
	claimdomain "github.com/yongdilou/TraceRoot-AI/backend/internal/domain/claim"
)

type ClaimRepository struct { db *pgxpool.Pool }

func NewClaimRepository(db *pgxpool.Pool) *ClaimRepository {
	return &ClaimRepository{db: db}
}

const claimSelect = "SELECT id::text, project_id::text, claim_key, claim_type, statement, scope, conditions, epistemic_status, approval_status, validation_status, revision, COALESCE(supersedes_claim_id::text, ''), created_at::text, updated_at::text FROM claims "

func (r *ClaimRepository) Create(ctx context.Context, input claimapp.CreateInput) (claimapp.Claim, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil { return claimapp.Claim{}, err }
	defer tx.Rollback(ctx)

	var item claimapp.Claim
	var scopeJSON, conditionsJSON []byte
	var epistemic, approval, validation string
	query := "INSERT INTO claims (project_id, claim_key, claim_type, statement, scope, conditions, epistemic_status, approval_status, validation_status) "+
		"VALUES ($1,$2,$3,$4,$5,$6,'UNKNOWN','DRAFT','NOT_TESTED') "+
		"RETURNING id::text, project_id::text, claim_key, claim_type, statement, scope, conditions, epistemic_status, approval_status, validation_status, revision, COALESCE(supersedes_claim_id::text, ''), created_at::text, updated_at::text"
	err = tx.QueryRow(ctx, query, input.ProjectID, input.Key, string(input.Type), input.Statement, input.Scope, input.Conditions).Scan(
		&item.ID, &item.ProjectID, &item.Key, &item.Type, &item.Statement, &scopeJSON, &conditionsJSON,
		&epistemic, &approval, &validation, &item.Revision, &item.SupersedesClaimID, &item.CreatedAt, &item.UpdatedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) {
			if pgErr.Code == "23505" { return claimapp.Claim{}, claimapp.ErrKeyConflict }
			if pgErr.Code == "23503" { return claimapp.Claim{}, claimapp.ErrNotFound }
		}
		return claimapp.Claim{}, err
	}
	item.Scope, item.Conditions = scopeJSON, conditionsJSON
	item.EpistemicStatus = claimdomain.EpistemicStatus(epistemic)
	item.ApprovalStatus = claimdomain.ApprovalStatus(approval)
	item.ValidationStatus = claimdomain.ValidationStatus(validation)

	payload, err := json.Marshal(map[string]any{
		"project_id": item.ProjectID, "claim_key": item.Key, "claim_type": item.Type,
		"statement": item.Statement, "revision": item.Revision,
		"epistemic_status": item.EpistemicStatus,
	})
	if err != nil { return claimapp.Claim{}, err }
	if _, err := appendClaimEventTx(ctx, tx, item.ID, "CLAIM_CREATED", input.RequestID, payload); err != nil {
		return claimapp.Claim{}, err
	}
	if err := tx.Commit(ctx); err != nil { return claimapp.Claim{}, err }
	return item, nil
}

func (r *ClaimRepository) GetByID(ctx context.Context, id string) (claimapp.Claim, error) {
	item, err := scanClaim(r.db.QueryRow(ctx, claimSelect+"WHERE id = $1", id))
	if errors.Is(err, pgx.ErrNoRows) { return claimapp.Claim{}, claimapp.ErrNotFound }
	if err != nil { return claimapp.Claim{}, err }
	evidence, err := r.listClaimEvidence(ctx, item.ID)
	if err != nil { return claimapp.Claim{}, err }
	item.Evidence = evidence
	return item, nil
}

func (r *ClaimRepository) List(ctx context.Context, projectID string, limit, offset int) ([]claimapp.Claim, error) {
	rows, err := r.db.Query(ctx, claimSelect+
		"WHERE project_id = $1 ORDER BY claim_key, revision DESC, created_at DESC LIMIT $2 OFFSET $3",
		projectID, limit, offset)
	if err != nil { return nil, err }
	defer rows.Close()
	items := make([]claimapp.Claim, 0)
	for rows.Next() {
		item, scanErr := scanClaim(rows)
		if scanErr != nil { return nil, scanErr }
		items = append(items, item)
	}
	if err := rows.Err(); err != nil { return nil, err }
	return items, nil
}

func (r *ClaimRepository) CreateRevision(ctx context.Context, claimID string, input claimapp.RevisionInput) (claimapp.Claim, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil { return claimapp.Claim{}, err }
	defer tx.Rollback(ctx)

	parent, err := scanClaim(tx.QueryRow(ctx, claimSelect+"WHERE id = $1 FOR UPDATE", claimID))
	if errors.Is(err, pgx.ErrNoRows) { return claimapp.Claim{}, claimapp.ErrNotFound }
	if err != nil { return claimapp.Claim{}, err }
	if parent.EpistemicStatus == claimdomain.EpistemicSuperseded {
		return claimapp.Claim{}, claimapp.ErrAlreadySuperseded
	}
	var hasSuccessor bool
	if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM claims WHERE supersedes_claim_id = $1)", claimID).Scan(&hasSuccessor); err != nil {
		return claimapp.Claim{}, err
	}
	if hasSuccessor { return claimapp.Claim{}, claimapp.ErrAlreadySuperseded }

	next := parent
	next.ID = ""
	next.Revision = parent.Revision + 1
	next.SupersedesClaimID = parent.ID
	next.Evidence = nil
	if input.Type != "" { next.Type = input.Type }
	if input.Statement != "" { next.Statement = input.Statement }
	if len(input.Scope) > 0 { next.Scope = input.Scope }
	if len(input.Conditions) > 0 { next.Conditions = input.Conditions }

	// Both versions and both event chains are committed atomically. The previous
	// Approval/Validation states are deliberately not copied onto the new revision.
	if _, err := tx.Exec(ctx,
		"UPDATE claims SET epistemic_status = 'SUPERSEDED', updated_at = now() WHERE id = $1",
		parent.ID); err != nil {
		return claimapp.Claim{}, err
	}

	var scopeJSON, conditionsJSON []byte
	var epistemic, approval, validation string
	err = tx.QueryRow(ctx,
		"INSERT INTO claims (project_id, claim_key, claim_type, statement, scope, conditions, epistemic_status, approval_status, validation_status, revision, supersedes_claim_id) "+
			"VALUES ($1,$2,$3,$4,$5,$6,'UNKNOWN','DRAFT','NOT_TESTED',$7,$8) "+
			"RETURNING id::text, project_id::text, claim_key, claim_type, statement, scope, conditions, epistemic_status, approval_status, validation_status, revision, COALESCE(supersedes_claim_id::text, ''), created_at::text, updated_at::text",
		next.ProjectID, next.Key, string(next.Type), next.Statement, next.Scope, next.Conditions, next.Revision, parent.ID,
	).Scan(
		&next.ID, &next.ProjectID, &next.Key, &next.Type, &next.Statement, &scopeJSON, &conditionsJSON,
		&epistemic, &approval, &validation, &next.Revision, &next.SupersedesClaimID, &next.CreatedAt, &next.UpdatedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) {
			if pgErr.Code == "23505" { return claimapp.Claim{}, claimapp.ErrAlreadySuperseded }
			if pgErr.Code == "23503" { return claimapp.Claim{}, claimapp.ErrNotFound }
		}
		return claimapp.Claim{}, err
	}
	next.Scope, next.Conditions = scopeJSON, conditionsJSON
	next.EpistemicStatus = claimdomain.EpistemicStatus(epistemic)
	next.ApprovalStatus = claimdomain.ApprovalStatus(approval)
	next.ValidationStatus = claimdomain.ValidationStatus(validation)

	parentPayload, err := json.Marshal(map[string]any{
		"superseded_by_claim_id": next.ID, "new_revision": next.Revision,
		"change_reason": input.ChangeReason,
	})
	if err != nil { return claimapp.Claim{}, err }
	if _, err := appendClaimEventTx(ctx, tx, parent.ID, "CLAIM_SUPERSEDED", input.RequestID, parentPayload); err != nil {
		return claimapp.Claim{}, err
	}
	childPayload, err := json.Marshal(map[string]any{
		"supersedes_claim_id": parent.ID, "revision": next.Revision,
		"change_reason": input.ChangeReason,
	})
	if err != nil { return claimapp.Claim{}, err }
	if _, err := appendClaimEventTx(ctx, tx, next.ID, "CLAIM_REVISION_CREATED", input.RequestID, childPayload); err != nil {
		return claimapp.Claim{}, err
	}
	if err := tx.Commit(ctx); err != nil { return claimapp.Claim{}, err }
	return next, nil
}

func (r *ClaimRepository) AttachEvidence(ctx context.Context, claimID string, input claimapp.AttachEvidenceInput) (claimapp.ClaimEvidence, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil { return claimapp.ClaimEvidence{}, err }
	defer tx.Rollback(ctx)

	var projectID string
	if err := tx.QueryRow(ctx, "SELECT project_id::text FROM claims WHERE id = $1", claimID).Scan(&projectID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) { return claimapp.ClaimEvidence{}, claimapp.ErrNotFound }
		return claimapp.ClaimEvidence{}, err
	}
	var lifecycle string
	if err := tx.QueryRow(ctx, "SELECT lifecycle_status FROM evidence WHERE id = $1 AND project_id = $2 FOR UPDATE", input.EvidenceID, projectID).Scan(&lifecycle); err != nil {
		if errors.Is(err, pgx.ErrNoRows) { return claimapp.ClaimEvidence{}, claimapp.ErrEvidenceNotFound }
		return claimapp.ClaimEvidence{}, err
	}
	if lifecycle != "ACTIVE" {
		return claimapp.ClaimEvidence{}, claimapp.ErrEvidenceInactive
	}
	// Evidence row locks precede Claim row locks across all evidence/Claim lifecycle operations.
	if err := tx.QueryRow(ctx, "SELECT project_id::text FROM claims WHERE id = $1 FOR UPDATE", claimID).Scan(&projectID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) { return claimapp.ClaimEvidence{}, claimapp.ErrNotFound }
		return claimapp.ClaimEvidence{}, err
	}

	tag, err := tx.Exec(ctx,
		"INSERT INTO claim_evidence (claim_id, evidence_id, project_id, relation_type, rationale) "+
			"VALUES ($1,$2,$3,$4,$5) ON CONFLICT (claim_id, evidence_id, relation_type) DO NOTHING",
		claimID, input.EvidenceID, projectID, string(input.RelationType), input.Rationale)
	if err != nil { return claimapp.ClaimEvidence{}, err }
	created := tag.RowsAffected() == 1

	var previousEpistemic, nextEpistemic string
	if created {
		if err := tx.QueryRow(ctx, "SELECT epistemic_status FROM claims WHERE id = $1", claimID).Scan(&previousEpistemic); err != nil {
			return claimapp.ClaimEvidence{}, err
		}
		nextEpistemic = previousEpistemic
		var supporting, contradicting int
		if err := tx.QueryRow(ctx,
			"SELECT COUNT(*) FILTER (WHERE ce.relation_type = 'SUPPORTS'), COUNT(*) FILTER (WHERE ce.relation_type = 'CONTRADICTS') "+
				"FROM claim_evidence ce JOIN evidence e ON e.id = ce.evidence_id AND e.project_id = ce.project_id "+
				"WHERE ce.claim_id = $1 AND e.lifecycle_status = 'ACTIVE'",
			claimID).Scan(&supporting, &contradicting); err != nil {
			return claimapp.ClaimEvidence{}, err
		}
		switch previousEpistemic {
		case "OBSERVED", "INFERRED", "EVIDENCE_SUPPORTED":
			if supporting == 0 { nextEpistemic = "UNKNOWN" } else if contradicting > 0 { nextEpistemic = "CONTESTED" }
		case "REFUTED":
			if contradicting == 0 { nextEpistemic = "UNKNOWN" } else if supporting > 0 { nextEpistemic = "CONTESTED" }
		case "CONTESTED":
			if supporting == 0 { nextEpistemic = "UNKNOWN" }
		}
		if nextEpistemic != previousEpistemic {
			if _, err := tx.Exec(ctx, "UPDATE claims SET epistemic_status = $1, updated_at = now() WHERE id = $2", nextEpistemic, claimID); err != nil {
				return claimapp.ClaimEvidence{}, err
			}
		}
	}

	var item claimapp.ClaimEvidence
	var taintJSON []byte
	err = tx.QueryRow(ctx,
		"SELECT ce.claim_id::text, ce.evidence_id::text, ce.relation_type, ce.rationale, "+
			"e.evidence_type, e.content_hash, e.lifecycle_status, e.taint_labels, ce.created_at::text "+
			"FROM claim_evidence ce JOIN evidence e ON e.id = ce.evidence_id AND e.project_id = ce.project_id "+
			"WHERE ce.claim_id = $1 AND ce.evidence_id = $2 AND ce.relation_type = $3",
		claimID, input.EvidenceID, string(input.RelationType)).Scan(
		&item.ClaimID, &item.EvidenceID, &item.RelationType, &item.Rationale,
		&item.EvidenceType, &item.ContentHash, &item.LifecycleStatus, &taintJSON, &item.CreatedAt)
	if err != nil { return claimapp.ClaimEvidence{}, err }
	if err := json.Unmarshal(taintJSON, &item.TaintLabels); err != nil { return claimapp.ClaimEvidence{}, fmt.Errorf("decode evidence taint labels: %w", err) }
	if item.TaintLabels == nil { item.TaintLabels = []string{} }

	if created {
		payload, marshalErr := json.Marshal(map[string]string{
			"evidence_id": input.EvidenceID, "relation_type": string(input.RelationType),
			"rationale": input.Rationale, "evidence_lifecycle_status": lifecycle,
			"previous_epistemic_status": previousEpistemic, "epistemic_status": nextEpistemic,
		})
		if marshalErr != nil { return claimapp.ClaimEvidence{}, marshalErr }
		if _, err := appendClaimEventTx(ctx, tx, claimID, "CLAIM_EVIDENCE_ATTACHED", input.RequestID, payload); err != nil {
			return claimapp.ClaimEvidence{}, err
		}
		if nextEpistemic != previousEpistemic {
			statusPayload, marshalErr := json.Marshal(map[string]string{
				"previous_status": previousEpistemic,
				"status": nextEpistemic,
				"cause": "EVIDENCE_ATTACHED",
				"evidence_id": input.EvidenceID,
			})
			if marshalErr != nil { return claimapp.ClaimEvidence{}, marshalErr }
			if _, err := appendClaimEventTx(ctx, tx, claimID, "EPISTEMIC_STATUS_CHANGED", input.RequestID, statusPayload); err != nil {
				return claimapp.ClaimEvidence{}, err
			}
		}
	}
	if err := tx.Commit(ctx); err != nil { return claimapp.ClaimEvidence{}, err }
	return item, nil
}

func (r *ClaimRepository) SetEpistemicStatus(ctx context.Context, claimID string, next claimdomain.EpistemicStatus, requestID string) (claimapp.Claim, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil { return claimapp.Claim{}, err }
	defer tx.Rollback(ctx)

	// Lock evidence in a stable order before locking the Claim row. This serializes
	// epistemic decisions with evidence lifecycle transitions without lock inversion.
	evidenceRows, err := tx.Query(ctx,
		"SELECT e.id FROM claim_evidence ce JOIN evidence e ON e.id = ce.evidence_id AND e.project_id = ce.project_id "+
			"WHERE ce.claim_id = $1 ORDER BY e.id FOR UPDATE OF e",
		claimID)
	if err != nil { return claimapp.Claim{}, err }
	for evidenceRows.Next() {
		var evidenceID string
		if err := evidenceRows.Scan(&evidenceID); err != nil { evidenceRows.Close(); return claimapp.Claim{}, err }
	}
	if err := evidenceRows.Err(); err != nil { evidenceRows.Close(); return claimapp.Claim{}, err }
	evidenceRows.Close()

	var current claimdomain.EpistemicStatus
	if err := tx.QueryRow(ctx, "SELECT epistemic_status FROM claims WHERE id = $1 FOR UPDATE", claimID).Scan(&current); err != nil {
		if errors.Is(err, pgx.ErrNoRows) { return claimapp.Claim{}, claimapp.ErrNotFound }
		return claimapp.Claim{}, err
	}
	if current == next || current == claimdomain.EpistemicSuperseded {
		return claimapp.Claim{}, claimapp.ErrInvalidTransition
	}

	var supporting, contradicting int
	err = tx.QueryRow(ctx,
		"SELECT COUNT(*) FILTER (WHERE ce.relation_type = 'SUPPORTS'), "+
			"COUNT(*) FILTER (WHERE ce.relation_type = 'CONTRADICTS') "+
			"FROM claim_evidence ce JOIN evidence e ON e.id = ce.evidence_id AND e.project_id = ce.project_id "+
			"WHERE ce.claim_id = $1 AND e.lifecycle_status = 'ACTIVE'",
		claimID).Scan(&supporting, &contradicting)
	if err != nil { return claimapp.Claim{}, err }

	if err := claimapp.ValidateEvidenceForEpistemicStatus(next, supporting, contradicting); err != nil {
		return claimapp.Claim{}, err
	}

	var item claimapp.Claim
	var scopeJSON, conditionsJSON []byte
	var epistemic, approval, validation string
	err = tx.QueryRow(ctx,
		"UPDATE claims SET epistemic_status = $1, updated_at = now() WHERE id = $2 "+
			"RETURNING id::text, project_id::text, claim_key, claim_type, statement, scope, conditions, epistemic_status, approval_status, validation_status, revision, COALESCE(supersedes_claim_id::text, ''), created_at::text, updated_at::text",
		string(next), claimID).Scan(
		&item.ID, &item.ProjectID, &item.Key, &item.Type, &item.Statement, &scopeJSON, &conditionsJSON,
		&epistemic, &approval, &validation, &item.Revision, &item.SupersedesClaimID, &item.CreatedAt, &item.UpdatedAt)
	if err != nil { return claimapp.Claim{}, err }
	item.Scope, item.Conditions = scopeJSON, conditionsJSON
	item.EpistemicStatus = claimdomain.EpistemicStatus(epistemic)
	item.ApprovalStatus = claimdomain.ApprovalStatus(approval)
	item.ValidationStatus = claimdomain.ValidationStatus(validation)

	payload, err := json.Marshal(map[string]string{
		"previous_status": string(current), "status": string(next),
	})
	if err != nil { return claimapp.Claim{}, err }
	if _, err := appendClaimEventTx(ctx, tx, claimID, "EPISTEMIC_STATUS_CHANGED", requestID, payload); err != nil {
		return claimapp.Claim{}, err
	}
	if err := tx.Commit(ctx); err != nil { return claimapp.Claim{}, err }
	return item, nil
}

func (r *ClaimRepository) CreateConflict(ctx context.Context, input claimapp.CreateConflictInput) (claimapp.Conflict, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil { return claimapp.Conflict{}, err }
	defer tx.Rollback(ctx)

	rows, err := tx.Query(ctx,
		"SELECT id::text FROM claims WHERE project_id = $1 AND id IN ($2,$3) ORDER BY id FOR UPDATE",
		input.ProjectID, input.LeftClaimID, input.RightClaimID)
	if err != nil { return claimapp.Conflict{}, err }
	found := make([]string, 0, 2)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil { rows.Close(); return claimapp.Conflict{}, err }
		found = append(found, id)
	}
	if err := rows.Err(); err != nil { rows.Close(); return claimapp.Conflict{}, err }
	rows.Close()
	if len(found) != 2 { return claimapp.Conflict{}, claimapp.ErrNotFound }

	var item claimapp.Conflict
	err = tx.QueryRow(ctx,
		"INSERT INTO conflicts (project_id, conflict_type, left_claim_id, right_claim_id, description) "+
			"VALUES ($1,$2,$3,$4,$5) RETURNING id::text, project_id::text, conflict_type, status, COALESCE(left_claim_id::text, ''), COALESCE(right_claim_id::text, ''), description, created_at::text",
		input.ProjectID, input.Type, input.LeftClaimID, input.RightClaimID, input.Description).Scan(
		&item.ID, &item.ProjectID, &item.Type, &item.Status, &item.LeftClaimID, &item.RightClaimID, &item.Description, &item.CreatedAt)
	if err != nil { return claimapp.Conflict{}, err }

	payload, err := json.Marshal(map[string]string{
		"conflict_id": item.ID, "conflict_type": item.Type,
		"counterpart_claim_id": input.RightClaimID, "description": item.Description,
	})
	if err != nil { return claimapp.Conflict{}, err }
	if _, err := appendClaimEventTx(ctx, tx, input.LeftClaimID, "CONFLICT_OPENED", input.RequestID, payload); err != nil {
		return claimapp.Conflict{}, err
	}
	payload, err = json.Marshal(map[string]string{
		"conflict_id": item.ID, "conflict_type": item.Type,
		"counterpart_claim_id": input.LeftClaimID, "description": item.Description,
	})
	if err != nil { return claimapp.Conflict{}, err }
	if _, err := appendClaimEventTx(ctx, tx, input.RightClaimID, "CONFLICT_OPENED", input.RequestID, payload); err != nil {
		return claimapp.Conflict{}, err
	}
	if err := tx.Commit(ctx); err != nil { return claimapp.Conflict{}, err }
	return item, nil
}

func (r *ClaimRepository) ListConflicts(ctx context.Context, projectID string, limit, offset int) ([]claimapp.Conflict, error) {
	rows, err := r.db.Query(ctx,
		"SELECT id::text, project_id::text, conflict_type, status, COALESCE(left_claim_id::text, ''), COALESCE(right_claim_id::text, ''), description, created_at::text "+
			"FROM conflicts WHERE project_id = $1 ORDER BY created_at DESC, id LIMIT $2 OFFSET $3",
		projectID, limit, offset)
	if err != nil { return nil, err }
	defer rows.Close()
	items := make([]claimapp.Conflict, 0)
	for rows.Next() {
		var item claimapp.Conflict
		if err := rows.Scan(&item.ID, &item.ProjectID, &item.Type, &item.Status, &item.LeftClaimID, &item.RightClaimID, &item.Description, &item.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil { return nil, err }
	return items, nil
}

func (r *ClaimRepository) ListEvents(ctx context.Context, claimID string, after int64, limit int) (claimapp.EventPage, error) {
	var exists bool
	if err := r.db.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM claims WHERE id = $1)", claimID).Scan(&exists); err != nil {
		return claimapp.EventPage{}, err
	}
	if !exists { return claimapp.EventPage{}, claimapp.ErrNotFound }
	rows, err := r.db.Query(ctx,
		"SELECT id::text, claim_id::text, sequence_no, event_type, actor_type, actor_id, payload, occurred_at::text, request_id, COALESCE(previous_event_hash,''), event_hash "+
			"FROM claim_events WHERE claim_id = $1 AND sequence_no > $2 ORDER BY sequence_no LIMIT $3",
		claimID, after, limit+1)
	if err != nil { return claimapp.EventPage{}, err }
	defer rows.Close()
	items := make([]claimapp.Event, 0, limit)
	hasMore := false
	for rows.Next() {
		var item claimapp.Event
		if err := rows.Scan(
			&item.ID, &item.ClaimID, &item.SequenceNo, &item.EventType, &item.ActorType, &item.ActorID,
			&item.Payload, &item.OccurredAt, &item.RequestID, &item.PreviousEventHash, &item.EventHash); err != nil {
			return claimapp.EventPage{}, err
		}
		if len(items) == limit { hasMore = true; break }
		items = append(items, item)
	}
	if err := rows.Err(); err != nil { return claimapp.EventPage{}, err }
	page := claimapp.EventPage{Items: items, After: after, HasMore: hasMore}
	if len(items) > 0 { page.NextAfter = items[len(items)-1].SequenceNo }
	return page, nil
}

func (r *ClaimRepository) listClaimEvidence(ctx context.Context, claimID string) ([]claimapp.ClaimEvidence, error) {
	rows, err := r.db.Query(ctx,
		"SELECT ce.claim_id::text, ce.evidence_id::text, ce.relation_type, ce.rationale, "+
			"e.evidence_type, e.content_hash, e.lifecycle_status, e.taint_labels, ce.created_at::text "+
			"FROM claim_evidence ce JOIN evidence e ON e.id = ce.evidence_id AND e.project_id = ce.project_id "+
			"WHERE ce.claim_id = $1 ORDER BY ce.created_at, ce.evidence_id, ce.relation_type LIMIT 200",
		claimID)
	if err != nil { return nil, err }
	defer rows.Close()
	items := make([]claimapp.ClaimEvidence, 0)
	for rows.Next() {
		var item claimapp.ClaimEvidence
		var taintJSON []byte
		if err := rows.Scan(
			&item.ClaimID, &item.EvidenceID, &item.RelationType, &item.Rationale,
			&item.EvidenceType, &item.ContentHash, &item.LifecycleStatus, &taintJSON, &item.CreatedAt); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(taintJSON, &item.TaintLabels); err != nil { return nil, fmt.Errorf("decode evidence taint labels: %w", err) }
		if item.TaintLabels == nil { item.TaintLabels = []string{} }
		items = append(items, item)
	}
	if err := rows.Err(); err != nil { return nil, err }
	return items, nil
}

type claimScanner interface { Scan(dest ...any) error }

func scanClaim(row claimScanner) (claimapp.Claim, error) {
	var item claimapp.Claim
	var scopeJSON, conditionsJSON []byte
	var epistemic, approval, validation string
	if err := row.Scan(
		&item.ID, &item.ProjectID, &item.Key, &item.Type, &item.Statement, &scopeJSON, &conditionsJSON,
		&epistemic, &approval, &validation, &item.Revision, &item.SupersedesClaimID, &item.CreatedAt, &item.UpdatedAt); err != nil {
		return claimapp.Claim{}, err
	}
	item.Scope, item.Conditions = scopeJSON, conditionsJSON
	item.EpistemicStatus = claimdomain.EpistemicStatus(epistemic)
	item.ApprovalStatus = claimdomain.ApprovalStatus(approval)
	item.ValidationStatus = claimdomain.ValidationStatus(validation)
	return item, nil
}

type claimEventEnvelope struct {
	ClaimID           string          `json:"claim_id"`
	SequenceNo        int64           `json:"sequence_no"`
	EventType         string          `json:"event_type"`
	ActorType         string          `json:"actor_type"`
	ActorID           string          `json:"actor_id"`
	Payload           json.RawMessage `json:"payload"`
	OccurredAt        string          `json:"occurred_at"`
	RequestID         string          `json:"request_id"`
	PreviousEventHash string          `json:"previous_event_hash"`
}

func appendClaimEventTx(ctx context.Context, tx pgx.Tx, claimID, kind, requestID string, payload []byte) (claimapp.Event, error) {
	var lockedID string
	if err := tx.QueryRow(ctx, "SELECT id::text FROM claims WHERE id = $1 FOR UPDATE", claimID).Scan(&lockedID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) { return claimapp.Event{}, claimapp.ErrNotFound }
		return claimapp.Event{}, err
	}
	var sequence int64 = 1
	previousHash := ""
	err := tx.QueryRow(ctx,
		"SELECT sequence_no, event_hash FROM claim_events WHERE claim_id = $1 ORDER BY sequence_no DESC LIMIT 1",
		claimID).Scan(&sequence, &previousHash)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) { return claimapp.Event{}, err }
	if err == nil { sequence++ }

	canonical := json.RawMessage(payload)
	var object map[string]any
	if err := json.Unmarshal(payload, &object); err != nil || object == nil {
		return claimapp.Event{}, fmt.Errorf("claim event payload must be a JSON object")
	}
	canonical, err = json.Marshal(object)
	if err != nil { return claimapp.Event{}, err }
	occurredAt := time.Now().UTC().Truncate(time.Microsecond)
	envelope := claimEventEnvelope{
		ClaimID: claimID, SequenceNo: sequence, EventType: kind,
		ActorType: "ANONYMOUS", ActorID: "", Payload: canonical,
		OccurredAt: occurredAt.Format(time.RFC3339Nano), RequestID: requestID,
		PreviousEventHash: previousHash,
	}
	raw, err := json.Marshal(envelope)
	if err != nil { return claimapp.Event{}, err }
	sum := sha256.Sum256(raw)
	eventHash := hex.EncodeToString(sum[:])

	var eventID, storedAt string
	err = tx.QueryRow(ctx,
		"INSERT INTO claim_events (claim_id, sequence_no, event_type, actor_type, actor_id, payload, occurred_at, request_id, previous_event_hash, event_hash) "+
			"VALUES ($1,$2,$3,'ANONYMOUS','',$4,$5,$6,$7,$8) RETURNING id::text, occurred_at::text",
		claimID, sequence, kind, string(canonical), occurredAt, requestID, nullableHash(previousHash), eventHash,
	).Scan(&eventID, &storedAt)
	if err != nil { return claimapp.Event{}, err }
	return claimapp.Event{
		ID: eventID, ClaimID: claimID, SequenceNo: sequence, EventType: kind,
		ActorType: "ANONYMOUS", Payload: canonical, OccurredAt: storedAt,
		RequestID: requestID, PreviousEventHash: previousHash, EventHash: eventHash,
	}, nil
}

var _ claimapp.Repository = (*ClaimRepository)(nil)
