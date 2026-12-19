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
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/evidencelifecycle"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/investigationevent"
)

type evidenceLifecycleEnvelope struct {
	EvidenceID        string `json:"evidence_id"`
	SequenceNo        int64  `json:"sequence_no"`
	EventType         string `json:"event_type"`
	FromStatus        string `json:"from_status"`
	ToStatus          string `json:"to_status"`
	Reason            string `json:"reason"`
	ActorType         string `json:"actor_type"`
	ActorID           string `json:"actor_id"`
	OccurredAt        string `json:"occurred_at"`
	RequestID         string `json:"request_id"`
	PreviousEventHash string `json:"previous_event_hash"`
}

type EvidenceLifecycleRepository struct {
	db *pgxpool.Pool
}

func NewEvidenceLifecycleRepository(db *pgxpool.Pool) *EvidenceLifecycleRepository {
	return &EvidenceLifecycleRepository{db: db}
}

func (r *EvidenceLifecycleRepository) Transition(ctx context.Context, input evidencelifecycle.TransitionInput) (evidencelifecycle.Event, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return evidencelifecycle.Event{}, err
	}
	defer tx.Rollback(ctx)

	var current string
	if err := tx.QueryRow(ctx,
		"SELECT lifecycle_status FROM evidence WHERE id = $1 AND project_id = $2 FOR UPDATE",
		input.EvidenceID, input.ProjectID,
	).Scan(&current); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return evidencelifecycle.Event{}, evidencelifecycle.ErrNotFound
		}
		return evidencelifecycle.Event{}, err
	}
	if current != string(evidencelifecycle.StatusActive) {
		return evidencelifecycle.Event{}, evidencelifecycle.ErrInvalidTransition
	}

	var sequence int64 = 1
	previousHash := ""
	err = tx.QueryRow(ctx,
		"SELECT sequence_no, event_hash FROM evidence_lifecycle_events WHERE evidence_id = $1 ORDER BY sequence_no DESC LIMIT 1",
		input.EvidenceID,
	).Scan(&sequence, &previousHash)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return evidencelifecycle.Event{}, err
	}
	if err == nil {
		sequence++
	}

	eventType := lifecycleEventType(input.ToStatus)
	occurredAt := time.Now().UTC().Truncate(time.Microsecond)
	envelope := evidenceLifecycleEnvelope{
		EvidenceID: input.EvidenceID,
		SequenceNo: sequence,
		EventType: eventType,
		FromStatus: current,
		ToStatus: string(input.ToStatus),
		Reason: input.Reason,
		ActorType: "ANONYMOUS",
		ActorID: "",
		OccurredAt: occurredAt.Format(time.RFC3339Nano),
		RequestID: input.RequestID,
		PreviousEventHash: previousHash,
	}
	raw, err := json.Marshal(envelope)
	if err != nil {
		return evidencelifecycle.Event{}, err
	}
	sum := sha256.Sum256(raw)
	eventHash := hex.EncodeToString(sum[:])

	var eventID string
	var storedAt string
	err = tx.QueryRow(ctx,
		"INSERT INTO evidence_lifecycle_events (evidence_id, sequence_no, event_type, from_status, to_status, reason, actor_type, actor_id, occurred_at, request_id, previous_event_hash, event_hash) "+
			"VALUES ($1,$2,$3,$4,$5,$6,'ANONYMOUS','',$7,$8,$9,$10) RETURNING id::text, occurred_at::text",
		input.EvidenceID, sequence, eventType, current, string(input.ToStatus), input.Reason,
		occurredAt, input.RequestID, nullableHash(previousHash), eventHash,
	).Scan(&eventID, &storedAt)
	if err != nil {
		return evidencelifecycle.Event{}, err
	}

	if _, err := tx.Exec(ctx,
		"UPDATE evidence SET lifecycle_status = $1 WHERE id = $2 AND project_id = $3",
		string(input.ToStatus), input.EvidenceID, input.ProjectID,
	); err != nil {
		return evidencelifecycle.Event{}, err
	}

	// Reconcile Claims that depend on this source. This path only demotes certainty:
	// it never promotes a Claim merely because contradicting evidence disappeared.
	claimRows, err := tx.Query(ctx,
		"SELECT DISTINCT ce.claim_id::text FROM claim_evidence ce "+
			"WHERE ce.evidence_id = $1 AND ce.project_id = $2 ORDER BY ce.claim_id::text",
		input.EvidenceID, input.ProjectID)
	if err != nil { return evidencelifecycle.Event{}, err }
	claimIDs := make([]string, 0)
	for claimRows.Next() {
		var claimID string
		if err := claimRows.Scan(&claimID); err != nil { claimRows.Close(); return evidencelifecycle.Event{}, err }
		claimIDs = append(claimIDs, claimID)
	}
	if err := claimRows.Err(); err != nil { claimRows.Close(); return evidencelifecycle.Event{}, err }
	claimRows.Close()

	for _, claimID := range claimIDs {
		var previous string
		if err := tx.QueryRow(ctx, "SELECT epistemic_status FROM claims WHERE id = $1 FOR UPDATE", claimID).Scan(&previous); err != nil {
			return evidencelifecycle.Event{}, err
		}
		var supporting, contradicting int
		if err := tx.QueryRow(ctx,
			"SELECT COUNT(*) FILTER (WHERE ce.relation_type = 'SUPPORTS'), COUNT(*) FILTER (WHERE ce.relation_type = 'CONTRADICTS') "+
				"FROM claim_evidence ce JOIN evidence e ON e.id = ce.evidence_id AND e.project_id = ce.project_id "+
				"WHERE ce.claim_id = $1 AND e.lifecycle_status = 'ACTIVE'",
			claimID).Scan(&supporting, &contradicting); err != nil {
			return evidencelifecycle.Event{}, err
		}
		next := previous
		switch previous {
		case "OBSERVED", "INFERRED", "EVIDENCE_SUPPORTED":
			if supporting == 0 { next = "UNKNOWN" } else if contradicting > 0 { next = "CONTESTED" }
		case "CONTESTED":
			if supporting == 0 { next = "UNKNOWN" }
		case "REFUTED":
			if contradicting == 0 { next = "UNKNOWN" } else if supporting > 0 { next = "CONTESTED" }
		}
		if next != previous {
			if _, err := tx.Exec(ctx,
				"UPDATE claims SET epistemic_status = $1, updated_at = now() WHERE id = $2",
				next, claimID); err != nil {
				return evidencelifecycle.Event{}, err
			}
		}
		claimPayload, marshalErr := json.Marshal(map[string]string{
			"evidence_id": input.EvidenceID,
			"evidence_to_status": string(input.ToStatus),
			"previous_epistemic_status": previous,
			"epistemic_status": next,
			"reason": input.Reason,
		})
		if marshalErr != nil { return evidencelifecycle.Event{}, marshalErr }
		if _, err := appendClaimEventTx(ctx, tx, claimID, "EVIDENCE_LIFECYCLE_CHANGED", input.RequestID, claimPayload); err != nil {
			return evidencelifecycle.Event{}, fmt.Errorf("append Claim evidence lifecycle event: %w", err)
		}
	}

	// Every investigation relying on this evidence receives an immutable event
	// in its own investigation timeline. The hypothesis status is not silently
	// rewritten: readers can see the now-inactive source and decide whether a
	// new investigation/reconciliation is required.
	rows, err := tx.Query(ctx,
		"SELECT DISTINCT h.investigation_id::text "+
			"FROM hypothesis_evidence he JOIN hypotheses h ON h.id = he.hypothesis_id AND h.project_id = he.project_id "+
			"WHERE he.evidence_id = $1 AND he.project_id = $2 ORDER BY h.investigation_id::text",
		input.EvidenceID, input.ProjectID,
	)
	if err != nil {
		return evidencelifecycle.Event{}, err
	}
	investigationIDs := make([]string, 0)
	for rows.Next() {
		var investigationID string
		if err := rows.Scan(&investigationID); err != nil {
			rows.Close()
			return evidencelifecycle.Event{}, err
		}
		investigationIDs = append(investigationIDs, investigationID)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return evidencelifecycle.Event{}, err
	}
	rows.Close()

	investigationPayload, err := json.Marshal(map[string]string{
		"evidence_id": input.EvidenceID,
		"from_status": current,
		"to_status": string(input.ToStatus),
		"reason": input.Reason,
		"evidence_event_hash": eventHash,
	})
	if err != nil {
		return evidencelifecycle.Event{}, err
	}
	for _, investigationID := range investigationIDs {
		investigationEventType := investigationevent.EventEvidenceLifecycleChanged
		if input.ToStatus == evidencelifecycle.StatusInvalidated {
			investigationEventType = investigationevent.EventEvidenceInvalidated
		}
		if _, err := appendInvestigationEventTx(ctx, tx, investigationID,
			investigationEventType, investigationevent.ActorAnonymous, "",
			input.RequestID, investigationID, investigationPayload); err != nil {
			return evidencelifecycle.Event{}, fmt.Errorf("append investigation evidence lifecycle event: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return evidencelifecycle.Event{}, err
	}
	return evidencelifecycle.Event{
		ID: eventID, EvidenceID: input.EvidenceID, SequenceNo: sequence,
		EventType: eventType, FromStatus: evidencelifecycle.Status(current),
		ToStatus: input.ToStatus, Reason: input.Reason, ActorType: "ANONYMOUS",
		OccurredAt: storedAt, RequestID: input.RequestID,
		PreviousEventHash: previousHash, EventHash: eventHash,
	}, nil
}

func (r *EvidenceLifecycleRepository) ListEvents(ctx context.Context, projectID, evidenceID string, after int64, limit int) (evidencelifecycle.Page, error) {
	var exists bool
	if err := r.db.QueryRow(ctx,
		"SELECT EXISTS(SELECT 1 FROM evidence WHERE id = $1 AND project_id = $2)",
		evidenceID, projectID,
	).Scan(&exists); err != nil {
		return evidencelifecycle.Page{}, err
	}
	if !exists {
		return evidencelifecycle.Page{}, evidencelifecycle.ErrNotFound
	}
	rows, err := r.db.Query(ctx,
		"SELECT id::text, evidence_id::text, sequence_no, event_type, from_status, to_status, reason, actor_type, actor_id, occurred_at::text, request_id, COALESCE(previous_event_hash,''), event_hash "+
			"FROM evidence_lifecycle_events WHERE evidence_id = $1 AND sequence_no > $2 ORDER BY sequence_no LIMIT $3",
		evidenceID, after, limit+1,
	)
	if err != nil {
		return evidencelifecycle.Page{}, err
	}
	defer rows.Close()

	items := make([]evidencelifecycle.Event, 0, limit)
	hasMore := false
	for rows.Next() {
		var item evidencelifecycle.Event
		var fromStatus, toStatus string
		if err := rows.Scan(
			&item.ID, &item.EvidenceID, &item.SequenceNo, &item.EventType, &fromStatus, &toStatus,
			&item.Reason, &item.ActorType, &item.ActorID, &item.OccurredAt, &item.RequestID,
			&item.PreviousEventHash, &item.EventHash,
		); err != nil {
			return evidencelifecycle.Page{}, err
		}
		item.FromStatus = evidencelifecycle.Status(fromStatus)
		item.ToStatus = evidencelifecycle.Status(toStatus)
		if len(items) == limit {
			hasMore = true
			break
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return evidencelifecycle.Page{}, err
	}
	page := evidencelifecycle.Page{Items: items, After: after, HasMore: hasMore}
	if len(items) > 0 {
		page.NextAfter = items[len(items)-1].SequenceNo
	}
	return page, nil
}

func lifecycleEventType(status evidencelifecycle.Status) string {
	switch status {
	case evidencelifecycle.StatusStale:
		return "MARKED_STALE"
	case evidencelifecycle.StatusExpired:
		return "MARKED_EXPIRED"
	case evidencelifecycle.StatusUnavailable:
		return "MARKED_UNAVAILABLE"
	case evidencelifecycle.StatusInvalidated:
		return "INVALIDATED"
	default:
		return "INVALID"
	}
}

var _ evidencelifecycle.Repository = (*EvidenceLifecycleRepository)(nil)
