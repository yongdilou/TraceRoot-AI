package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/investigation"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/investigationevent"
)

type InvestigationWorkflowRepository struct { db *pgxpool.Pool }
func NewInvestigationWorkflowRepository(db *pgxpool.Pool) *InvestigationWorkflowRepository { return &InvestigationWorkflowRepository{db:db} }

func (r *InvestigationWorkflowRepository) CreateHypothesis(ctx context.Context,in investigation.CreateHypothesisInput)(investigation.Hypothesis,error){
 tx,err:=r.db.Begin(ctx);if err!=nil{return investigation.Hypothesis{},err};defer tx.Rollback(ctx)
 var item investigation.Hypothesis
 err=tx.QueryRow(ctx,"SELECT project_id::text FROM investigations WHERE id=$1 FOR UPDATE",in.InvestigationID).Scan(&item.ProjectID)
 if errors.Is(err,pgx.ErrNoRows){return investigation.Hypothesis{},investigation.ErrNotFound};if err!=nil{return investigation.Hypothesis{},err}
 err=tx.QueryRow(ctx,`INSERT INTO hypotheses(investigation_id,project_id,statement,status,falsification_conditions,alternative_explanations)
 VALUES($1,$2,$3,'PROPOSED',$4,$5)
 RETURNING id::text,investigation_id::text,project_id::text,statement,status,created_at`,
 in.InvestigationID,item.ProjectID,in.Statement,jsonBytes(in.FalsificationConditions),jsonBytes(in.Alternatives)).Scan(
 &item.ID,&item.InvestigationID,&item.ProjectID,&item.Statement,&item.Status,&item.CreatedAt)
 if err!=nil{return investigation.Hypothesis{},err}
 item.Rationale,item.ExpectedEvidence=in.Rationale,in.ExpectedEvidence
 item.FalsificationConditions,item.Alternatives=in.FalsificationConditions,in.Alternatives
 item.Uncertainty,item.NextAction=in.Uncertainty,in.NextAction
 item.CreatedByType,item.CreatedBy,item.UpdatedAt=in.CreatedByType,in.CreatedBy,item.CreatedAt
 _,err=tx.Exec(ctx,`INSERT INTO hypothesis_details(hypothesis_id,project_id,rationale,expected_evidence,uncertainty,next_action,created_by_type,created_by)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8)`,item.ID,item.ProjectID,item.Rationale,jsonBytes(item.ExpectedEvidence),item.Uncertainty,item.NextAction,item.CreatedByType,item.CreatedBy)
 if err!=nil{return investigation.Hypothesis{},err}
 payload,_:=json.Marshal(map[string]any{"hypothesis_id":item.ID,"statement":item.Statement,"status":item.Status})
 if _,err=appendInvestigationEventTx(ctx,tx,item.InvestigationID,investigationevent.EventHypothesisCreated,
 investigationevent.ActorType(in.CreatedByType),in.CreatedBy,"",item.InvestigationID,payload);err!=nil{return investigation.Hypothesis{},err}
 if err=tx.Commit(ctx);err!=nil{return investigation.Hypothesis{},err};return item,nil
}

func(r *InvestigationWorkflowRepository)ListHypotheses(ctx context.Context,investigationID string)([]investigation.Hypothesis,error){
 rows,err:=r.db.Query(ctx,`SELECT h.id::text,h.investigation_id::text,h.project_id::text,h.statement,h.status,
 h.falsification_conditions,h.alternative_explanations,h.created_at,COALESCE(d.rationale,''),COALESCE(d.expected_evidence,'[]'::jsonb),
 COALESCE(d.uncertainty,''),COALESCE(d.next_action,''),COALESCE(d.created_by_type,'SYSTEM'),COALESCE(d.created_by,''),COALESCE(d.updated_at,h.created_at)
 FROM hypotheses h LEFT JOIN hypothesis_details d ON d.hypothesis_id=h.id WHERE h.investigation_id=$1 ORDER BY h.created_at,h.id`,investigationID)
 if err!=nil{return nil,err};defer rows.Close();result:=make([]investigation.Hypothesis,0)
 for rows.Next(){var item investigation.Hypothesis;var status string;var falsification,alternatives,expected []byte
 if err:=rows.Scan(&item.ID,&item.InvestigationID,&item.ProjectID,&item.Statement,&status,&falsification,&alternatives,&item.CreatedAt,
 &item.Rationale,&expected,&item.Uncertainty,&item.NextAction,&item.CreatedByType,&item.CreatedBy,&item.UpdatedAt);err!=nil{return nil,err}
 item.Status=investigation.HypothesisStatus(status);_ = json.Unmarshal(falsification,&item.FalsificationConditions);_ = json.Unmarshal(alternatives,&item.Alternatives);_ = json.Unmarshal(expected,&item.ExpectedEvidence);result=append(result,item)}
 return result,rows.Err()
}

func(r *InvestigationWorkflowRepository)UpdateHypothesisStatus(ctx context.Context,id string,status investigation.HypothesisStatus,actorType,actorID string)(investigation.Hypothesis,error){
 tx,err:=r.db.Begin(ctx);if err!=nil{return investigation.Hypothesis{},err};defer tx.Rollback(ctx)
 var item investigation.Hypothesis;var oldStatus string
 err=tx.QueryRow(ctx,`SELECT h.investigation_id::text,h.project_id::text,h.statement,h.status,h.created_at
 FROM hypotheses h JOIN investigations i ON i.id=h.investigation_id WHERE h.id=$1 FOR UPDATE OF i,h`,id).
 Scan(&item.InvestigationID,&item.ProjectID,&item.Statement,&oldStatus,&item.CreatedAt)
 if errors.Is(err,pgx.ErrNoRows){return investigation.Hypothesis{},investigation.ErrNotFound};if err!=nil{return investigation.Hypothesis{},err}
 if !allowedHypothesisTransition(investigation.HypothesisStatus(oldStatus),status){return investigation.Hypothesis{},investigation.ErrInvalidHypothesis}
 if _,err=tx.Exec(ctx,"UPDATE hypotheses SET status=$2 WHERE id=$1",id,string(status));err!=nil{return investigation.Hypothesis{},err}
 item.ID=id;item.Status=status;item.UpdatedAt=time.Now().UTC()
 payload,_:=json.Marshal(map[string]any{"hypothesis_id":id,"from":oldStatus,"to":status})
 if _,err=appendInvestigationEventTx(ctx,tx,item.InvestigationID,investigationevent.EventHypothesisStatus,
 investigationevent.ActorType(actorType),actorID,"",item.InvestigationID,payload);err!=nil{return investigation.Hypothesis{},err}
 if err=tx.Commit(ctx);err!=nil{return investigation.Hypothesis{},err};return item,nil
}
func allowedHypothesisTransition(from,to investigation.HypothesisStatus)bool{
 switch from{
 case investigation.HypothesisProposed:return to==investigation.HypothesisInvestigating||to==investigation.HypothesisInconclusive
 case investigation.HypothesisInvestigating:return to==investigation.HypothesisSupported||to==investigation.HypothesisWeakened||to==investigation.HypothesisRefuted||to==investigation.HypothesisInconclusive
 case investigation.HypothesisWeakened:return to==investigation.HypothesisInvestigating||to==investigation.HypothesisRefuted||to==investigation.HypothesisInconclusive
 default:return false}
}

func(r *InvestigationWorkflowRepository)CreateHypothesisTest(ctx context.Context,in investigation.CreateTestInput)(investigation.HypothesisTest,error){
 tx,err:=r.db.Begin(ctx);if err!=nil{return investigation.HypothesisTest{},err};defer tx.Rollback(ctx)
 var item investigation.HypothesisTest;var investigationID string
 err=tx.QueryRow(ctx,`SELECT h.investigation_id::text FROM investigations i
 JOIN hypotheses h ON h.investigation_id=i.id WHERE h.id=$1 FOR UPDATE OF i,h`,in.HypothesisID).Scan(&investigationID)
 if errors.Is(err,pgx.ErrNoRows){return investigation.HypothesisTest{},investigation.ErrNotFound};if err!=nil{return investigation.HypothesisTest{},err}
 err=tx.QueryRow(ctx,`INSERT INTO hypothesis_tests(hypothesis_id,project_id,test_key,test_kind,proposition,expected_if_true,expected_if_false,method,performed_by_type,performed_by)
 SELECT h.id,h.project_id,$2,$3,$4,$5,$6,$7,$8,$9 FROM hypotheses h WHERE h.id=$1
 RETURNING id::text,hypothesis_id::text,project_id::text,test_key,test_kind,proposition,expected_if_true,expected_if_false,result_status,method,performed_by_type,performed_by,created_at`,
 in.HypothesisID,in.TestKey,in.TestKind,in.Proposition,in.ExpectedIfTrue,in.ExpectedIfFalse,in.Method,in.PerformedByType,in.PerformedBy).
 Scan(&item.ID,&item.HypothesisID,&item.ProjectID,&item.TestKey,&item.TestKind,&item.Proposition,&item.ExpectedIfTrue,&item.ExpectedIfFalse,
 &item.ResultStatus,&item.Method,&item.PerformedByType,&item.PerformedBy,&item.CreatedAt)
 if err!=nil{return investigation.HypothesisTest{},err}
 item.ResultSummary=""
 payload,_:=json.Marshal(map[string]any{"test_id":item.ID,"hypothesis_id":item.HypothesisID,"test_key":item.TestKey,"test_kind":item.TestKind})
 if _,err=appendInvestigationEventTx(ctx,tx,investigationID,investigationevent.EventHypothesisTestCreated,
 investigationevent.ActorType(in.PerformedByType),in.PerformedBy,"",item.HypothesisID,payload);err!=nil{return investigation.HypothesisTest{},err}
 if err=tx.Commit(ctx);err!=nil{return investigation.HypothesisTest{},err};return item,nil
}

func(r *InvestigationWorkflowRepository)ListHypothesisTests(ctx context.Context,hypothesisID string)([]investigation.HypothesisTest,error){
 rows,err:=r.db.Query(ctx,`SELECT id::text,hypothesis_id::text,project_id::text,test_key,test_kind,proposition,expected_if_true,expected_if_false,
 result_status,method,performed_by_type,performed_by,performed_at,created_at,result_summary FROM hypothesis_tests WHERE hypothesis_id=$1 ORDER BY created_at,id`,hypothesisID)
 if err!=nil{return nil,err};defer rows.Close();result:=make([]investigation.HypothesisTest,0)
 for rows.Next(){var item investigation.HypothesisTest
 if err:=rows.Scan(&item.ID,&item.HypothesisID,&item.ProjectID,&item.TestKey,&item.TestKind,&item.Proposition,&item.ExpectedIfTrue,&item.ExpectedIfFalse,
 &item.ResultStatus,&item.Method,&item.PerformedByType,&item.PerformedBy,&item.PerformedAt,&item.CreatedAt,&item.ResultSummary);err!=nil{return nil,err};result=append(result,item)}
 return result,rows.Err()
}

func(r *InvestigationWorkflowRepository)AttachHypothesisEvidence(ctx context.Context,in investigation.AttachEvidenceInput)(investigation.HypothesisEvidence,error){
 tx,err:=r.db.Begin(ctx);if err!=nil{return investigation.HypothesisEvidence{},err};defer tx.Rollback(ctx)
 var item investigation.HypothesisEvidence;var investigationID string
 err=tx.QueryRow(ctx,`SELECT i.id::text,h.project_id::text FROM investigations i
 JOIN hypotheses h ON h.investigation_id=i.id WHERE h.id=$1 FOR UPDATE OF i,h`,in.HypothesisID).
 Scan(&investigationID,&item.ProjectID)
 if errors.Is(err,pgx.ErrNoRows){return investigation.HypothesisEvidence{},investigation.ErrNotFound};if err!=nil{return investigation.HypothesisEvidence{},err}
 err=tx.QueryRow(ctx,`INSERT INTO hypothesis_evidence(
 hypothesis_id,evidence_id,project_id,relation_type,rationale,assessed_by_type,assessed_by,assessment_version)
 SELECT $1,e.id,$3,$4,$5,$6,$7,$8 FROM evidence e
 WHERE e.id=$2 AND e.project_id=$3 AND e.lifecycle_status IN ('ACTIVE','REANCHORED')
 ON CONFLICT(hypothesis_id,evidence_id,relation_type) DO UPDATE SET
 rationale=EXCLUDED.rationale,assessed_by_type=EXCLUDED.assessed_by_type,
 assessed_by=EXCLUDED.assessed_by,assessment_version=EXCLUDED.assessment_version
 RETURNING hypothesis_id::text,evidence_id::text,project_id::text,relation_type,rationale,
 assessed_by_type,assessed_by,assessment_version,created_at`,
 in.HypothesisID,in.EvidenceID,item.ProjectID,string(in.RelationType),in.Rationale,
 in.AssessedByType,in.AssessedBy,in.AssessmentVersion).Scan(
 &item.HypothesisID,&item.EvidenceID,&item.ProjectID,&item.RelationType,&item.Rationale,
 &item.AssessedByType,&item.AssessedBy,&item.AssessmentVersion,&item.CreatedAt)
 if errors.Is(err,pgx.ErrNoRows){return investigation.HypothesisEvidence{},investigation.ErrEvidenceUnavailable};if err!=nil{return investigation.HypothesisEvidence{},err}
 payload,_:=json.Marshal(map[string]any{"hypothesis_id":item.HypothesisID,"evidence_id":item.EvidenceID,
 "relation_type":item.RelationType,"rationale":item.Rationale})
 if _,err=appendInvestigationEventTx(ctx,tx,investigationID,investigationevent.EventEvidenceAttached,
 investigationevent.ActorType(in.AssessedByType),in.AssessedBy,"",item.HypothesisID,payload);err!=nil{return investigation.HypothesisEvidence{},err}
 if err=tx.Commit(ctx);err!=nil{return investigation.HypothesisEvidence{},err};return item,nil
}

func(r *InvestigationWorkflowRepository)ListHypothesisEvidence(ctx context.Context,hypothesisID string)([]investigation.HypothesisEvidence,error){
 rows,err:=r.db.Query(ctx,`SELECT he.hypothesis_id::text,he.evidence_id::text,he.project_id::text,
 he.relation_type,he.rationale,he.assessed_by_type,he.assessed_by,he.assessment_version,
 e.evidence_type,e.source_locator,e.source_version,e.content_hash,e.lifecycle_status,e.taint_labels,he.created_at
 FROM hypothesis_evidence he JOIN evidence e ON e.id=he.evidence_id AND e.project_id=he.project_id
 WHERE he.hypothesis_id=$1 ORDER BY he.created_at,he.evidence_id,he.relation_type`,hypothesisID)
 if err!=nil{return nil,err};defer rows.Close();result:=make([]investigation.HypothesisEvidence,0)
 for rows.Next(){var item investigation.HypothesisEvidence;var relation string;var locator,taint []byte
 if err:=rows.Scan(&item.HypothesisID,&item.EvidenceID,&item.ProjectID,&relation,&item.Rationale,&item.AssessedByType,
 &item.AssessedBy,&item.AssessmentVersion,&item.EvidenceType,&locator,&item.SourceVersion,&item.ContentHash,
 &item.LifecycleStatus,&taint,&item.CreatedAt);err!=nil{return nil,err}
 item.RelationType=investigation.EvidenceRelationType(relation);item.SourceLocator=locator;item.TaintLabels=taint;result=append(result,item)}
 return result,rows.Err()
}

func(r *InvestigationWorkflowRepository)RecordHypothesisTestResult(ctx context.Context,in investigation.RecordTestResultInput)(investigation.HypothesisTest,error){
 tx,err:=r.db.Begin(ctx);if err!=nil{return investigation.HypothesisTest{},err};defer tx.Rollback(ctx)
 var investigationID,projectID string
 err=tx.QueryRow(ctx,`SELECT i.id::text,t.project_id::text FROM investigations i
 JOIN hypotheses h ON h.investigation_id=i.id JOIN hypothesis_tests t ON t.hypothesis_id=h.id
 WHERE t.id=$1 FOR UPDATE OF i,h,t`,in.TestID).Scan(&investigationID,&projectID)
 if errors.Is(err,pgx.ErrNoRows){return investigation.HypothesisTest{},investigation.ErrNotFound};if err!=nil{return investigation.HypothesisTest{},err}
 var item investigation.HypothesisTest
 err=tx.QueryRow(ctx,`UPDATE hypothesis_tests SET result_status=$2,result_summary=$3,
 performed_by_type=$4,performed_by=$5,performed_at=now() WHERE id=$1
 RETURNING id::text,hypothesis_id::text,project_id::text,test_key,test_kind,proposition,expected_if_true,
 expected_if_false,result_status,result_summary,method,performed_by_type,performed_by,performed_at,created_at`,
 in.TestID,string(in.Status),in.Summary,in.PerformedByType,in.PerformedBy).Scan(
 &item.ID,&item.HypothesisID,&item.ProjectID,&item.TestKey,&item.TestKind,&item.Proposition,
 &item.ExpectedIfTrue,&item.ExpectedIfFalse,&item.ResultStatus,&item.ResultSummary,&item.Method,
 &item.PerformedByType,&item.PerformedBy,&item.PerformedAt,&item.CreatedAt)
 if err!=nil{return investigation.HypothesisTest{},err}
 for _,evidenceID:=range in.EvidenceIDs{
  var exists bool
  if err=tx.QueryRow(ctx,`SELECT EXISTS(SELECT 1 FROM evidence WHERE id=$1 AND project_id=$2
   AND lifecycle_status IN ('ACTIVE','REANCHORED'))`,evidenceID,projectID).Scan(&exists);err!=nil{return investigation.HypothesisTest{},err}
  if !exists{return investigation.HypothesisTest{},investigation.ErrEvidenceUnavailable}
  if _,err=tx.Exec(ctx,`INSERT INTO hypothesis_test_evidence(test_id,evidence_id,project_id,relation_type)
   VALUES($1,$2,$3,'OBSERVED_DURING') ON CONFLICT DO NOTHING`,in.TestID,evidenceID,projectID);err!=nil{return investigation.HypothesisTest{},err}
 }
 payload,_:=json.Marshal(map[string]any{"test_id":item.ID,"hypothesis_id":item.HypothesisID,
 "status":item.ResultStatus,"summary":item.ResultSummary,"evidence_ids":in.EvidenceIDs})
 if _,err=appendInvestigationEventTx(ctx,tx,investigationID,investigationevent.EventHypothesisTestResultRecorded,
 investigationevent.ActorType(in.PerformedByType),in.PerformedBy,"",item.ID,payload);err!=nil{return investigation.HypothesisTest{},err}
 if err=tx.Commit(ctx);err!=nil{return investigation.HypothesisTest{},err};return item,nil
}

func jsonBytes(v any)[]byte{b,_:=json.Marshal(v);return b}
