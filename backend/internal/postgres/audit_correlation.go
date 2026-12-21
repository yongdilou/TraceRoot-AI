package postgres

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/auditcorrelation"
)

type AuditCorrelationRepository struct {
	db *pgxpool.Pool
}

func NewAuditCorrelationRepository(db *pgxpool.Pool) *AuditCorrelationRepository {
	return &AuditCorrelationRepository{db: db}
}

// ListByRequestID returns metadata only. Payloads remain in their original
// domain event streams and are intentionally not joined into this projection.
func (r *AuditCorrelationRepository) ListByRequestID(
	ctx context.Context, projectID, requestID string, limit, offset int,
) (auditcorrelation.Page, error) {
	const query = `
		WITH correlated_events AS (
			SELECT
				ce.id::text AS event_id,
				'CLAIM'::text AS source,
				'CLAIM'::text AS resource_type,
				ce.claim_id::text AS resource_id,
				ce.event_type,
				ce.actor_type,
				ce.actor_id,
				NULL::text AS actor_subject,
				ce.occurred_at,
				ce.request_id,
				ce.sequence_no,
				COALESCE(ce.previous_event_hash, '') AS previous_event_hash,
				ce.event_hash
			FROM claim_events ce
			JOIN claims c ON c.id = ce.claim_id
			WHERE c.project_id = $1 AND ce.request_id = $2

			UNION ALL

			SELECT
				ie.id::text AS event_id,
				'INVESTIGATION'::text AS source,
				'INVESTIGATION'::text AS resource_type,
				ie.investigation_id::text AS resource_id,
				ie.event_type,
				ie.actor_type,
				ie.actor_id,
				NULL::text AS actor_subject,
				ie.occurred_at,
				ie.request_id,
				ie.sequence_no,
				COALESCE(ie.previous_event_hash, '') AS previous_event_hash,
				ie.event_hash
			FROM investigation_events ie
			JOIN investigations i ON i.id = ie.investigation_id
			WHERE i.project_id = $1 AND ie.request_id = $2

			UNION ALL

			SELECT
				me.id::text AS event_id,
				'PROJECT_MEMBERSHIP'::text AS source,
				'PROJECT_MEMBER'::text AS resource_type,
				me.subject AS resource_id,
				me.event_type,
				NULL::text AS actor_type,
				NULL::text AS actor_id,
				me.actor_subject,
				me.occurred_at,
				me.request_id,
				0::bigint AS sequence_no,
				''::text AS previous_event_hash,
				''::text AS event_hash
			FROM project_membership_events me
			WHERE me.project_id = $1 AND me.request_id = $2
		)
		SELECT
			event_id, source, resource_type, resource_id, event_type,
			COALESCE(actor_type, ''), COALESCE(actor_id, ''), COALESCE(actor_subject, ''),
			occurred_at, request_id, sequence_no, previous_event_hash, event_hash
		FROM correlated_events
		ORDER BY occurred_at DESC, source ASC, event_id ASC
		LIMIT $3 OFFSET $4
	`

	rows, err := r.db.Query(ctx, query, projectID, requestID, limit+1, offset)
	if err != nil {
		return auditcorrelation.Page{}, err
	}
	defer rows.Close()

	items := make([]auditcorrelation.Event, 0, limit)
	hasMore := false
	for rows.Next() {
		var item auditcorrelation.Event
		if err := rows.Scan(
			&item.EventID, &item.Source, &item.ResourceType, &item.ResourceID, &item.EventType,
			&item.ActorType, &item.ActorID, &item.ActorSubject, &item.OccurredAt,
			&item.RequestID, &item.SequenceNo, &item.PreviousEventHash, &item.EventHash,
		); err != nil {
			return auditcorrelation.Page{}, err
		}
		if len(items) == limit {
			hasMore = true
			break
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return auditcorrelation.Page{}, err
	}

	return auditcorrelation.Page{
		Items: items,
		HasMore: hasMore,
	}, nil
}

var _ auditcorrelation.Repository = (*AuditCorrelationRepository)(nil)
