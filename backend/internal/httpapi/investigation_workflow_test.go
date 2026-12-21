package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/investigation"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/investigationevent"
)

type workflowMemory struct {
	hypotheses []investigation.Hypothesis
	tests map[string][]investigation.HypothesisTest
	evidence map[string][]investigation.HypothesisEvidence
}
func (m *workflowMemory) CreateHypothesis(_ context.Context,in investigation.CreateHypothesisInput)(investigation.Hypothesis,error){
	item:=investigation.Hypothesis{ID:"b1a18888-122b-4c91-b2c5-7e4f2e7f4c11",InvestigationID:in.InvestigationID,
		ProjectID:"d9428888-122b-4c91-b2c5-7e4f2e7f4c11",Statement:in.Statement,Rationale:in.Rationale,
		ExpectedEvidence:in.ExpectedEvidence,FalsificationConditions:in.FalsificationConditions,Alternatives:in.Alternatives,
		Status:investigation.HypothesisProposed,CreatedByType:in.CreatedByType,CreatedBy:in.CreatedBy,CreatedAt:time.Now(),UpdatedAt:time.Now()}
	m.hypotheses=append(m.hypotheses,item);return item,nil
}
func (m *workflowMemory) ListHypotheses(context.Context,string)([]investigation.Hypothesis,error){return m.hypotheses,nil}
func (m *workflowMemory) UpdateHypothesisStatus(_ context.Context,id string,status investigation.HypothesisStatus,_,_ string)(investigation.Hypothesis,error){
	for i:=range m.hypotheses{if m.hypotheses[i].ID==id{m.hypotheses[i].Status=status;return m.hypotheses[i],nil}}
	return investigation.Hypothesis{},investigation.ErrNotFound
}
func (m *workflowMemory) CreateHypothesisTest(_ context.Context,in investigation.CreateTestInput)(investigation.HypothesisTest,error){
	item:=investigation.HypothesisTest{ID:"c1a18888-122b-4c91-b2c5-7e4f2e7f4c11",HypothesisID:in.HypothesisID,TestKey:in.TestKey,
		TestKind:in.TestKind,Proposition:in.Proposition,Method:in.Method,ResultStatus:investigation.TestNotRun,
		PerformedByType:in.PerformedByType,PerformedBy:in.PerformedBy,CreatedAt:time.Now()}
	if m.tests==nil{m.tests=make(map[string][]investigation.HypothesisTest)}
	m.tests[in.HypothesisID]=append(m.tests[in.HypothesisID],item);return item,nil
}
func (m *workflowMemory) ListHypothesisTests(_ context.Context,id string)([]investigation.HypothesisTest,error){return m.tests[id],nil}
func (m *workflowMemory) AttachHypothesisEvidence(_ context.Context,in investigation.AttachEvidenceInput)(investigation.HypothesisEvidence,error){
	item:=investigation.HypothesisEvidence{HypothesisID:in.HypothesisID,EvidenceID:in.EvidenceID,ProjectID:"d9428888-122b-4c91-b2c5-7e4f2e7f4c11",
		RelationType:in.RelationType,Rationale:in.Rationale,AssessedByType:in.AssessedByType,AssessedBy:in.AssessedBy,
		AssessmentVersion:in.AssessmentVersion,CreatedAt:time.Now()}
	if m.evidence==nil{m.evidence=make(map[string][]investigation.HypothesisEvidence)}
	m.evidence[in.HypothesisID]=append(m.evidence[in.HypothesisID],item);return item,nil
}
func (m *workflowMemory) ListHypothesisEvidence(_ context.Context,id string)([]investigation.HypothesisEvidence,error){return m.evidence[id],nil}
func (m *workflowMemory) RecordHypothesisTestResult(_ context.Context,in investigation.RecordTestResultInput)(investigation.HypothesisTest,error){
	for key,items:=range m.tests{for i:=range items{if items[i].ID==in.TestID{
		items[i].ResultStatus=in.Status;items[i].ResultSummary=in.Summary
		performedAt:=time.Now();items[i].PerformedAt=&performedAt
		m.tests[key]=items;return items[i],nil
	}}}
	return investigation.HypothesisTest{},investigation.ErrNotFound
}

type workflowEvents struct{}
func (workflowEvents) List(context.Context,string,int64,int)(investigationevent.Page,error){return investigationevent.Page{},nil}
type workflowInvestigationRepo struct{item investigation.Investigation}
func (r *workflowInvestigationRepo) Create(context.Context,investigation.CreateInput,[]byte,[]byte)(investigation.Investigation,error){return r.item,nil}
func (r *workflowInvestigationRepo) GetByID(_ context.Context,id string)(investigation.Investigation,error){
	if id!=r.item.ID{return investigation.Investigation{},investigation.ErrNotFound};return r.item,nil
}
var _ = errors.Is

func newWorkflowRouter() (*gin.Engine,*workflowMemory) {
	gin.SetMode(gin.TestMode)
	investigationID:="a1a18888-122b-4c91-b2c5-7e4f2e7f4c11"
	repo:=&workflowInvestigationRepo{item:investigation.Investigation{ID:investigationID,ProjectID:"d9428888-122b-4c91-b2c5-7e4f2e7f4c11"}}
	memory:=&workflowMemory{}
	service:=investigation.NewServiceWithWorkflow(repo,workflowEvents{},memory)
	return NewRouter(Dependencies{InvestigationService:service}),memory
}

func TestCreateAndListHypothesisRoutes(t *testing.T){
	router,memory:=newWorkflowRouter()
	body:=`{"statement":"Empty IDs omit the expected query filter.","rationale":"The repository only adds an ID predicate for non-empty IDs.","expected_evidence":["A query without the ID condition"],"falsification_conditions":["An upstream predicate still limits the result"],"alternatives":["The caller always passes IDs"],"actor_type":"AGENT","actor_id":"investigation-agent"}`
	rec:=httptest.NewRecorder();req:=httptest.NewRequest(http.MethodPost,"/api/v1/investigations/a1a18888-122b-4c91-b2c5-7e4f2e7f4c11/hypotheses",strings.NewReader(body));router.ServeHTTP(rec,req)
	if rec.Code!=http.StatusCreated{t.Fatalf("expected 201, got %d: %s",rec.Code,rec.Body.String())}
	if len(memory.hypotheses)!=1||memory.hypotheses[0].Status!=investigation.HypothesisProposed{t.Fatalf("unexpected hypotheses: %#v",memory.hypotheses)}
	var response investigation.Hypothesis;if err:=json.Unmarshal(rec.Body.Bytes(),&response);err!=nil{t.Fatal(err)}
	if response.ID!="b1a18888-122b-4c91-b2c5-7e4f2e7f4c11"{t.Fatalf("unexpected response %#v",response)}
	rec=httptest.NewRecorder();req=httptest.NewRequest(http.MethodGet,"/api/v1/investigations/a1a18888-122b-4c91-b2c5-7e4f2e7f4c11/hypotheses",nil);router.ServeHTTP(rec,req)
	if rec.Code!=http.StatusOK||!strings.Contains(rec.Body.String(),"falsification_conditions"){t.Fatalf("unexpected list response %d: %s",rec.Code,rec.Body.String())}
}
func TestHypothesisStatusTransitionRoute(t *testing.T){
	router,memory:=newWorkflowRouter();memory.hypotheses=[]investigation.Hypothesis{{ID:"b1a18888-122b-4c91-b2c5-7e4f2e7f4c11",Status:investigation.HypothesisProposed}}
	body:=`{"status":"INVESTIGATING","actor_type":"HUMAN","actor_id":"reviewer"}`
	rec:=httptest.NewRecorder();req:=httptest.NewRequest(http.MethodPatch,"/api/v1/hypotheses/b1a18888-122b-4c91-b2c5-7e4f2e7f4c11/status",strings.NewReader(body));router.ServeHTTP(rec,req)
	if rec.Code!=http.StatusOK||memory.hypotheses[0].Status!=investigation.HypothesisInvestigating{t.Fatalf("unexpected status transition %d: %s",rec.Code,rec.Body.String())}
}
func TestCreateHypothesisTestRouteStartsNotRun(t *testing.T){
	router,memory:=newWorkflowRouter()
	body:=`{"test_key":"check-parent-filter","test_kind":"SOURCE_INSPECTION","proposition":"Inspect the query filter and all callers.","expected_if_true":"No mandatory caller-side filter exists.","expected_if_false":"An upstream filter constrains the query.","method":{"commit":"0123456789abcdef0123456789abcdef01234567"},"actor_type":"AGENT","actor_id":"investigation-agent"}`
	rec:=httptest.NewRecorder();req:=httptest.NewRequest(http.MethodPost,"/api/v1/hypotheses/b1a18888-122b-4c91-b2c5-7e4f2e7f4c11/tests",strings.NewReader(body));router.ServeHTTP(rec,req)
	if rec.Code!=http.StatusCreated{t.Fatalf("expected 201, got %d: %s",rec.Code,rec.Body.String())}
	if len(memory.tests["b1a18888-122b-4c91-b2c5-7e4f2e7f4c11"])!=1||memory.tests["b1a18888-122b-4c91-b2c5-7e4f2e7f4c11"][0].ResultStatus!=investigation.TestNotRun{
		t.Fatalf("test must start NOT_RUN: %#v",memory.tests)
	}
}
func TestAttachEvidenceToHypothesisRoute(t *testing.T){
	router,memory:=newWorkflowRouter()
	body:=`{"evidence_id":"e1a18888-122b-4c91-b2c5-7e4f2e7f4c11","relation_type":"CONTRADICTS","rationale":"This observation contradicts the candidate explanation.","actor_type":"HUMAN","actor_id":"reviewer","assessment_version":"v1"}`
	rec:=httptest.NewRecorder();req:=httptest.NewRequest(http.MethodPost,"/api/v1/hypotheses/b1a18888-122b-4c91-b2c5-7e4f2e7f4c11/evidence",strings.NewReader(body));router.ServeHTTP(rec,req)
	if rec.Code!=http.StatusCreated{t.Fatalf("expected 201, got %d: %s",rec.Code,rec.Body.String())}
	if len(memory.evidence["b1a18888-122b-4c91-b2c5-7e4f2e7f4c11"])!=1||memory.evidence["b1a18888-122b-4c91-b2c5-7e4f2e7f4c11"][0].RelationType!=investigation.EvidenceContradicts{
		t.Fatalf("unexpected evidence relation: %#v",memory.evidence)
	}
}
func TestRecordHypothesisTestResultRoute(t *testing.T){
	router,memory:=newWorkflowRouter()
	memory.tests=map[string][]investigation.HypothesisTest{"b1a18888-122b-4c91-b2c5-7e4f2e7f4c11":{
		{ID:"c1a18888-122b-4c91-b2c5-7e4f2e7f4c11",HypothesisID:"b1a18888-122b-4c91-b2c5-7e4f2e7f4c11",ResultStatus:investigation.TestNotRun},
	}}
	body:=`{"status":"INCONCLUSIVE","summary":"The sample was incomplete; no conclusion can be drawn.","evidence_ids":["e1a18888-122b-4c91-b2c5-7e4f2e7f4c11"],"actor_type":"HUMAN","actor_id":"reviewer"}`
	rec:=httptest.NewRecorder();req:=httptest.NewRequest(http.MethodPatch,"/api/v1/hypothesis-tests/c1a18888-122b-4c91-b2c5-7e4f2e7f4c11/result",strings.NewReader(body));router.ServeHTTP(rec,req)
	if rec.Code!=http.StatusOK{t.Fatalf("expected 200, got %d: %s",rec.Code,rec.Body.String())}
	got:=memory.tests["b1a18888-122b-4c91-b2c5-7e4f2e7f4c11"][0]
	if got.ResultStatus!=investigation.TestInconclusive||got.ResultSummary==""{t.Fatalf("unexpected test result: %#v",got)}
}
