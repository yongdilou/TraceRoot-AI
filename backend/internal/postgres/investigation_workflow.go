package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/investigation"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/investigationevent"
)

type InvestigationWorkflowRepository struct {
	db *pgxpool.Pool
}

func NewInvestigationWorkflowRepository(db *pgxpool.Pool) *InvestigationWorkflowRepository {
	return &InvestigationWorkflowRepository{db: db}
}

func (r *InvestigationWorkflowRepository) CreateHypothesis(ctx context.Context, in investigation.CreateHypothesisInput) (investigation.Hypothesis, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil { return investigation.Hypothesis{}, err }
	defer tx.Rollback(ctx)

	var item investigation.Hypothesis
	err = tx.QueryRow(ctx, `
		INSERT INTO hypotheses (
			investigation_id, project_id, statement, status,
			falsification_conditions, alternative_explanations
		)
		SELECT i.id, i.project_id, $2, 'PROPOSED', $3, $4
		FROM investigations i WHERE i.id = $1
		RETURNING id::text, investigation_id::text, project_id::text, statement, status, created_at
	`, in.InvestigationID, in.Statement, jsonBytes(in.FalsificationConditions), jsonBytes(in.Alternatives)).Scan(
		&item.ID, &item.InvestigationID, &item.ProjectID, &item.Statement, &item.Status, &item.CreatedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" { return investigation.Hypothesis{}, investigation.ErrNotFound }
		if errors.Is(err, pgx.ErrNoRows) { return investigation.Hypothesis{}, investigation.ErrNotFound }
		return investigation.Hypothesis{}, err
	}
	item.Rationale, item.ExpectedEvidence = in.Rationale, in.ExpectedEvidence
	item.FalsificationConditions, item.Alternatives = in.FalsificationConditions, in.Alternatives
	item.Uncertainty, item.NextAction = in.Uncertainty, in.NextAction
	item.CreatedByType, item.CreatedBy, item.UpdatedAt = in.CreatedByType, in.CreatedBy, item.CreatedAt

	_, err = tx.Exec(ctx, `
		INSERT INTO hypothesis_details (
			hypothesis_id, project_id, rationale, expected_evidence,
			uncertainty, next_action, created_by_type, created_by
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
	`, item.ID, item.ProjectID, item.Rationale, jsonBytes(item.ExpectedEvidence),
		item.Uncertainty, item.NextAction, item.CreatedByType, item.CreatedBy)
	if err != nil { return investigation.Hypothesis{}, err }

	payload, _ := json.Marshal(map[string]any{"hypothesis_id": item.ID, "statement": item.Statement, "status": item.Status})
	if _, err := appendInvestigationEventTx(ctx, tx, item.InvestigationID,
		investigationevent.EventHypothesisCreated, actorType(in.CreatedByType), in.CreatedBy, "", item.InvestigationID, payload); err != nil {
		return investigation.Hypothesis{}, err
	}
	if err := tx.Commit(ctx); err != nil { return investigation.Hypothesis{}, err }
	return item, nil
}

func (r *InvestigationWorkflowRepository) ListHypotheses(ctx context.Context, investigationID string) ([]investigation.Hypothesis, error) {
	rows, err := r.db.Query(ctx, `
		SELECT h.id::text, h.investigation_id::text, h.project_id::text, h.statement, h.status,
			h.falsification_conditions, h.alternative_explanations, h.created_at,
			COALESCE(d.rationale,''), COALESCE(d.expected_evidence,'[]'::jsonb),
			COALESCE(d.uncertainty,''), COALESCE(d.next_action,''),
			COALESCE(d.created_by_type,'SYSTEM'), COALESCE(d.created_by,''),
			COALESCE(d.updated_at,h.created_at)
		FROM hypotheses h
		LEFT JOIN hypothesis_details d ON d.hypothesis_id=h.id
		WHERE h.investigation_id=$1
		ORDER BY h.created_at, h.id
	`, investigationID)
	if err != nil { return nil, err }
	defer rows.Close()
	result := make([]investigation.Hypothesis, 0)
	for rows.Next() {
		var item investigation.Hypothesis
		var status string
		var falsification, alternatives, expected []byte
		if err := rows.Scan(&item.ID,&item.InvestigationID,&item.ProjectID,&item.Statement,&status,
			&falsification,&alternatives,&item.CreatedAt,&item.Rationale,&expected,
			&item.Uncertainty,&item.NextAction,&item.CreatedByType,&item.CreatedBy,&item.UpdatedAt); err != nil { return nil, err }
		item.Status=investigation.HypothesisStatus(status)
		_ = json.Unmarshal(falsification,&item.FalsificationConditions)
		_ = json.Unmarshal(alternatives,&item.Alternatives)
		_ = json.Unmarshal(expected,&item.ExpectedEvidence)
		result=append(result,item)
	}
	return result, rows.Err()
}

func (r *InvestigationWorkflowRepository) UpdateHypothesisStatus(ctx context.Context, id string, status investigation.HypothesisStatus, actorType, actorID string) (investigation.Hypothesis, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil { return investigation.Hypothesis{}, err }
	defer tx.Rollback(ctx)

	var item investigation.Hypothesis
	var oldStatus string
	err=tx.QueryRow(ctx,`
		SELECT h.investigation_id::text,h.project_id::text,h.statement,h.status,h.created_at
		FROM hypotheses h WHERE h.id=$1 FOR UPDATE
	`,id).Scan(&item.InvestigationID,&item.ProjectID,&item.Statement,&oldStatus,&item.CreatedAt)
	if errors.Is(err,pgx.ErrNoRows){return investigation.Hypothesis{},investigation.ErrNotFound}
	if err!=nil{return investigation.Hypothesis{},err}
	if !allowedHypothesisTransition(investigation.HypothesisStatus(oldStatus),status) {
		return investigation.Hypothesis{}, investigation.ErrInvalidHypothesis
	}
	_,err=tx.Exec(ctx,"UPDATE hypotheses SET status=$2 WHERE id=$1",id,string(status))
	if err!=nil{return investigation.Hypothesis{},err}
	item.ID=id;item.Status=status;item.UpdatedAt=time.Now().UTC()
	payload,_:=json.Marshal(map[string]any{"hypothesis_id":id,"from":oldStatus,"to":status})
	if _,err:=appendInvestigationEventTx(ctx,tx,item.InvestigationID,
		investigationevent.EventHypothesisStatus,actorTypeValue(actorType),actorID,"",item.InvestigationID,payload);err!=nil{return investigation.Hypothesis{},err}
	if err:=tx.Commit(ctx);err!=nil{return investigation.Hypothesis{},err}
	return item,nil
}

func allowedHypothesisTransition(from,to investigation.HypothesisStatus) bool {
	switch from {
	case investigation.HypothesisProposed:
		return to==investigation.HypothesisInvestigating || to==investigation.HypothesisInconclusive
	case investigation.HypothesisInvestigating:
		return to==investigation.HypothesisSupported || to==investigation.HypothesisWeakened ||
			to==investigation.HypothesisRefuted || to==investigation.HypothesisInconclusive
	case investigation.HypothesisWeakened:
		return to==investigation.HypothesisInvestigating || to==investigation.HypothesisRefuted || to==investigation.HypothesisInconclusive
	default:
		return false
	}
}

func (r *InvestigationWorkflowRepository) CreateHypothesisTest(ctx context.Context, in investigation.CreateTestInput) (investigation.HypothesisTest, error) {
	tx,err:=r.db.Begin(ctx);if err!=nil{return investigation.HypothesisTest{},err};defer tx.Rollback(ctx)
	var item investigation.HypothesisTest
	err=tx.QueryRow(ctx,`
		INSERT INTO hypothesis_tests (
			hypothesis_id, project_id, test_key, test_kind, proposition,
			expected_if_true, expected_if_false, method, performed_by_type, performed_by
		)
		SELECT h.id,h.project_id,$2,$3,$4,$5,$6,$7,$8,$9
		FROM hypotheses h WHERE h.id=$1
		RETURNING id::text,hypothesis_id::text,project_id::text,test_key,test_kind,proposition,
			expected_if_true,expected_if_false,result_status,method,performed_by_type,performed_by,created_at
	`,in.HypothesisID,in.TestKey,in.TestKind,in.Proposition,in.ExpectedIfTrue,in.ExpectedIfFalse,
		in.Method,in.PerformedByType,in.PerformedBy).Scan(
		&item.ID,&item.HypothesisID,&item.ProjectID,&item.TestKey,&item.TestKind,&item.Proposition,
		&item.ExpectedIfTrue,&item.ExpectedIfFalse,&item.ResultStatus,&item.Method,
		&item.PerformedByType,&item.PerformedBy,&item.CreatedAt)
	if errors.Is(err,pgx.ErrNoRows){return investigation.HypothesisTest{},investigation.ErrNotFound}
	if err!=nil{return investigation.HypothesisTest{},err}
	_,err=tx.Exec(ctx,"SELECT 1 FROM hypotheses WHERE id=$1 FOR UPDATE",item.HypothesisID)
	if err!=nil{return investigation.HypothesisTest{},err}
	payload,_:=json.Marshal(map[string]any{"test_id":item.ID,"hypothesis_id":item.HypothesisID,"test_key":item.TestKey,"test_kind":item.TestKind})
	if _,err:=appendInvestigationEventTx(ctx,tx,investigationIDForHypothesis(ctx,tx,item.HypothesisID),
		investigationevent.EventStatusChanged,actorType(in.PerformedByType),in.PerformedBy,"",item.HypothesisID,payload);err!=nil{return investigation.HypothesisTest{},err}
	if err:=tx.Commit(ctx);err!=nil{return investigation.HypothesisTest{},err}
	return item,nil
}

func investigationIDForHypothesis(ctx context.Context, tx pgx.Tx, hypothesisID string) string {
	var id string
	_ = tx.QueryRow(ctx,"SELECT investigation_id::text FROM hypotheses WHERE id=$1",hypothesisID).Scan(&id)
	return id
}

func (r *InvestigationWorkflowRepository) ListHypothesisTests(ctx context.Context, hypothesisID string) ([]investigation.HypothesisTest,error) {
	rows,err:=r.db.Query(ctx,`
		SELECT id::text,hypothesis_id::text,project_id::text,test_key,test_kind,proposition,
			expected_if_true,expected_if_false,result_status,method,performed_by_type,performed_by,performed_at,created_at
		FROM hypothesis_tests WHERE hypothesis_id=$1 ORDER BY created_at,id
	`,hypothesisID)
	if err!=nil{return nil,err};defer rows.Close()
	result:=make([]investigation.HypothesisTest,0)
	for rows.Next(){var item investigation.HypothesisTest
		if err:=rows.Scan(&item.ID,&item.HypothesisID,&item.ProjectID,&item.TestKey,&item.TestKind,&item.Proposition,
			&item.ExpectedIfTrue,&item.ExpectedIfFalse,&item.ResultStatus,&item.Method,&item.PerformedByType,&item.PerformedBy,
			&item.PerformedAt,&item.CreatedAt);err!=nil{return nil,err}
		result=append(result,item)}
	return result,rows.Err()
}

func jsonBytes(value any) []byte { raw,_:=json.Marshal(value);return raw }
func actorType(value string) investigationevent.ActorType { return investigationevent.ActorType(value) }
func actorTypeValue(value string) investigationevent.ActorType { return investigationevent.ActorType(value) }
