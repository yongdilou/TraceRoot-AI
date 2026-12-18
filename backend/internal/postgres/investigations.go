package postgres

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/investigation"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/investigationevent"
)

type InvestigationRepository struct {
	db *pgxpool.Pool
}

func NewInvestigationRepository(db *pgxpool.Pool) *InvestigationRepository {
	return &InvestigationRepository{db: db}
}

func (r *InvestigationRepository) Create(
	ctx context.Context,
	input investigation.CreateInput,
	anchorsJSON, budgetJSON []byte,
) (investigation.Investigation, error) {
	const query = `
		INSERT INTO investigations (project_id, title, problem_statement, input_anchors, budget)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id::text, project_id::text, title, problem_statement, status,
			input_anchors, budget, created_at, updated_at
	`
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return investigation.Investigation{}, err
	}
	defer tx.Rollback(ctx)

	var result investigation.Investigation
	err = tx.QueryRow(ctx, query,
		input.ProjectID, input.Title, input.ProblemStatement, anchorsJSON, budgetJSON,
	).Scan(
		&result.ID, &result.ProjectID, &result.Title, &result.ProblemStatement,
		&result.Status, &result.InputAnchors, &result.Budget, &result.CreatedAt, &result.UpdatedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			return investigation.Investigation{}, investigation.ErrProjectNotFound
		}
		return investigation.Investigation{}, err
	}

	eventPayload, err := json.Marshal(map[string]string{"project_id": result.ProjectID})
	if err != nil {
		return investigation.Investigation{}, err
	}
	if _, err := appendInvestigationEventTx(ctx, tx, result.ID,
		investigationevent.EventInvestigationCreated, investigationevent.ActorSystem, "api",
		input.RequestID, result.ID, eventPayload); err != nil {
		return investigation.Investigation{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return investigation.Investigation{}, err
	}
	return result, nil
}

func (r *InvestigationRepository) GetByID(ctx context.Context, id string) (investigation.Investigation, error) {
	const query = `
		SELECT id::text, project_id::text, title, problem_statement, status,
			input_anchors, budget, created_at, updated_at
		FROM investigations WHERE id = $1
	`
	var result investigation.Investigation
	err := r.db.QueryRow(ctx, query, id).Scan(
		&result.ID, &result.ProjectID, &result.Title, &result.ProblemStatement,
		&result.Status, &result.InputAnchors, &result.Budget, &result.CreatedAt, &result.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return investigation.Investigation{}, investigation.ErrNotFound
	}
	if err != nil {
		return investigation.Investigation{}, err
	}
	return result, nil
}
