package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/investigation"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/investigationevent"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/investigationrunner"
)

type InvestigationRunRepository struct {
	db *pgxpool.Pool
}

func NewInvestigationRunRepository(db *pgxpool.Pool) *InvestigationRunRepository {
	return &InvestigationRunRepository{db: db}
}

// AppendStep persists the step and its event-ledger entry in one transaction.
// The parent row lock serializes step numbers and per-investigation event order.
func (r *InvestigationRunRepository) AppendStep(ctx context.Context, investigationID string, step investigationrunner.Step) (investigationrunner.Step, error) {
	kind, err := toolStepEventType(step.Status)
	if err != nil {
		return investigationrunner.Step{}, err
	}
	if step.InputSummary == nil {
		step.InputSummary = json.RawMessage("{}")
	}
	if step.OutputSummary == nil {
		step.OutputSummary = json.RawMessage("{}")
	}
	if step.TokenUsage == nil {
		step.TokenUsage = json.RawMessage("{}")
	}

	tx, err := r.db.Begin(ctx)
	if err != nil {
		return investigationrunner.Step{}, err
	}
	defer tx.Rollback(ctx)

	var lockedID string
	if err := tx.QueryRow(ctx, "SELECT id::text FROM investigations WHERE id = $1 FOR UPDATE", investigationID).Scan(&lockedID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return investigationrunner.Step{}, investigation.ErrNotFound
		}
		return investigationrunner.Step{}, err
	}

	if err := tx.QueryRow(ctx,
		"SELECT COALESCE(MAX(step_no), 0) + 1 FROM investigation_steps WHERE investigation_id = $1",
		investigationID).Scan(&step.StepNo); err != nil {
		return investigationrunner.Step{}, err
	}
	step.InvestigationID = investigationID
	err = tx.QueryRow(ctx,
		"INSERT INTO investigation_steps (investigation_id, run_id, step_no, tool_name, purpose, input_summary, output_summary, status, duration_ms, token_usage) "+
			"VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) RETURNING id::text, created_at",
		investigationID, step.RunID, step.StepNo, step.ToolName, step.Purpose, []byte(step.InputSummary),
		[]byte(step.OutputSummary), step.Status, step.DurationMS, []byte(step.TokenUsage),
	).Scan(&step.ID, &step.CreatedAt)
	if err != nil {
		return investigationrunner.Step{}, err
	}

	eventPayload, err := json.Marshal(map[string]any{
		"step_id": step.ID,
		"run_id": step.RunID,
		"step_no": step.StepNo,
		"tool_name": step.ToolName,
		"status": step.Status,
		"duration_ms": step.DurationMS,
		"input_summary": step.InputSummary,
		"output_summary": step.OutputSummary,
	})
	if err != nil {
		return investigationrunner.Step{}, err
	}
	if _, err := appendInvestigationEventTx(ctx, tx, investigationID, kind,
		investigationevent.ActorSystem, "bounded-orchestrator", "", step.RunID, eventPayload); err != nil {
		return investigationrunner.Step{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return investigationrunner.Step{}, err
	}
	return step, nil
}

func (r *InvestigationRunRepository) ListSteps(ctx context.Context, investigationID, runID string, limit int) ([]investigationrunner.Step, error) {
	if limit < 1 || limit > 100 {
		return nil, fmt.Errorf("invalid investigation step limit")
	}
	var rows pgx.Rows
	var err error
	selectColumns := "SELECT id::text, investigation_id::text, run_id::text, step_no, tool_name, purpose, input_summary, output_summary, status, COALESCE(duration_ms,0), token_usage, created_at FROM investigation_steps "
	if runID == "" {
		rows, err = r.db.Query(ctx, selectColumns+"WHERE investigation_id = $1 ORDER BY step_no LIMIT $2", investigationID, limit)
	} else {
		rows, err = r.db.Query(ctx, selectColumns+"WHERE investigation_id = $1 AND run_id = $2 ORDER BY step_no LIMIT $3", investigationID, runID, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]investigationrunner.Step, 0)
	for rows.Next() {
		var item investigationrunner.Step
		if err := rows.Scan(&item.ID, &item.InvestigationID, &item.RunID, &item.StepNo, &item.ToolName, &item.Purpose,
			&item.InputSummary, &item.OutputSummary, &item.Status, &item.DurationMS, &item.TokenUsage, &item.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

func toolStepEventType(status string) (investigationevent.EventType, error) {
	switch status {
	case "SUCCEEDED":
		return investigationevent.EventToolStepSucceeded, nil
	case "SKIPPED":
		return investigationevent.EventToolStepSkipped, nil
	case "BLOCKED":
		return investigationevent.EventToolStepBlocked, nil
	case "FAILED":
		return investigationevent.EventToolStepFailed, nil
	case "TIMED_OUT":
		return investigationevent.EventToolStepTimedOut, nil
	default:
		return "", fmt.Errorf("invalid investigation step status %q", status)
	}
}
