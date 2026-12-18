package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/investigation"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/investigationevent"
)

var ErrInvalidEventPage = errors.New("invalid investigation event page")

type InvestigationEventRepository struct {
	db *pgxpool.Pool
}

func NewInvestigationEventRepository(db *pgxpool.Pool) *InvestigationEventRepository {
	return &InvestigationEventRepository{db: db}
}

func (r *InvestigationEventRepository) Append(ctx context.Context, investigationID string,
	kind investigationevent.EventType, actor investigationevent.ActorType, actorID, requestID, correlationID string,
	payload []byte) (investigationevent.Event, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return investigationevent.Event{}, err
	}
	defer tx.Rollback(ctx)

	event, err := appendInvestigationEventTx(ctx, tx, investigationID, kind, actor, actorID, requestID, correlationID, payload)
	if err != nil {
		return investigationevent.Event{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return investigationevent.Event{}, err
	}
	return event, nil
}

func appendInvestigationEventTx(ctx context.Context, tx pgx.Tx, investigationID string,
	kind investigationevent.EventType, actor investigationevent.ActorType, actorID, requestID, correlationID string,
	payload []byte) (investigationevent.Event, error) {
	var lockedID string
	if err := tx.QueryRow(ctx,
		"SELECT id::text FROM investigations WHERE id = $1 FOR UPDATE", investigationID,
	).Scan(&lockedID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return investigationevent.Event{}, fmt.Errorf("investigation not found")
		}
		return investigationevent.Event{}, err
	}

	var sequence int64 = 1
	previousHash := ""
	err := tx.QueryRow(ctx,
		"SELECT sequence_no, event_hash FROM investigation_events WHERE investigation_id = $1 ORDER BY sequence_no DESC LIMIT 1",
		investigationID,
	).Scan(&sequence, &previousHash)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return investigationevent.Event{}, err
	}
	if err == nil {
		sequence++
	}

	event, err := investigationevent.New(investigationID, sequence, kind, actor, actorID,
		time.Now().UTC().Truncate(time.Microsecond), requestID, correlationID, payload, previousHash)
	if err != nil {
		return investigationevent.Event{}, err
	}

	err = tx.QueryRow(ctx,
		"INSERT INTO investigation_events (investigation_id, sequence_no, event_type, actor_type, actor_id, occurred_at, request_id, correlation_id, payload, previous_event_hash, event_hash) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11) RETURNING id::text, occurred_at",
		event.InvestigationID, event.SequenceNo, string(event.EventType), string(event.ActorType),
		event.ActorID, event.OccurredAt, event.RequestID, event.CorrelationID, []byte(event.Payload),
		nullableHash(event.PreviousEventHash), event.EventHash,
	).Scan(&event.ID, &event.OccurredAt)
	if err != nil {
		return investigationevent.Event{}, err
	}
	return event, nil
}

func (r *InvestigationEventRepository) List(ctx context.Context, investigationID string, after int64, limit int) (investigationevent.Page, error) {
	if after < 0 || limit < 1 || limit > 100 {
		return investigationevent.Page{}, ErrInvalidEventPage
	}
	var exists bool
	if err := r.db.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM investigations WHERE id = $1)", investigationID).Scan(&exists); err != nil {
		return investigationevent.Page{}, err
	}
	if !exists {
		return investigationevent.Page{}, investigation.ErrNotFound
	}

	rows, err := r.db.Query(ctx,
		"SELECT id::text, investigation_id::text, sequence_no, event_type, actor_type, actor_id, occurred_at, request_id, correlation_id, payload, COALESCE(previous_event_hash, ''), event_hash FROM investigation_events WHERE investigation_id = $1 AND sequence_no > $2 ORDER BY sequence_no LIMIT $3",
		investigationID, after, limit+1)
	if err != nil {
		return investigationevent.Page{}, err
	}
	defer rows.Close()

	items := make([]investigationevent.Event, 0, limit)
	hasMore := false
	for rows.Next() {
		var item investigationevent.Event
		var kind, actor string
		if err := rows.Scan(&item.ID, &item.InvestigationID, &item.SequenceNo, &kind, &actor, &item.ActorID,
			&item.OccurredAt, &item.RequestID, &item.CorrelationID, &item.Payload,
			&item.PreviousEventHash, &item.EventHash); err != nil {
			return investigationevent.Page{}, err
		}
		if len(items) == limit {
			hasMore = true
			break
		}
		item.EventType = investigationevent.EventType(kind)
		item.ActorType = investigationevent.ActorType(actor)
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return investigationevent.Page{}, err
	}
	page := investigationevent.Page{Items: items, After: after, HasMore: hasMore}
	if len(items) > 0 {
		page.NextAfter = items[len(items)-1].SequenceNo
	}
	return page, nil
}

func nullableHash(value string) any {
	if value == "" {
		return nil
	}
	return value
}
