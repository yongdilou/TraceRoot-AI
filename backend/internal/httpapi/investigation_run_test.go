package httpapi

import (
	"context"
	"encoding/json"
	"github.com/gin-gonic/gin"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/investigation"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/investigationevent"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/investigationrunner"
)

const testRunID = "a1a18888-122b-4c91-b2c5-7e4f2e7f4c11"

type runTestInvestigationReader struct { item investigation.Investigation }
func (f *runTestInvestigationReader) GetByID(context.Context,string)(investigation.Investigation,error){return f.item,nil}

type runTestEventStore struct { kinds []investigationevent.EventType }
func (f *runTestEventStore) Append(_ context.Context,id string,kind investigationevent.EventType,
	_ investigationevent.ActorType,_,_,_ string,_ []byte)(investigationevent.Event,error){
	f.kinds=append(f.kinds,kind)
	return investigationevent.Event{InvestigationID:id,EventType:kind},nil
}

type runTestStepStore struct {
	items []investigationrunner.Step
	listRunID string
}
func (f *runTestStepStore) AppendStep(_ context.Context,_ string,item investigationrunner.Step)(investigationrunner.Step,error){
	item.StepNo=len(f.items)+1
	item.ID="step-"+string(rune('0'+item.StepNo))
	f.items=append(f.items,item)
	return item,nil
}
func (f *runTestStepStore) ListSteps(_ context.Context,_ string,runID string,_ int)([]investigationrunner.Step,error){
	f.listRunID=runID
	return f.items,nil
}

func TestInvestigationRunRoutesExposeResultAndPersistedSteps(t *testing.T) {
	gin.SetMode(gin.TestMode)
	anchors,_:=json.Marshal(investigation.Anchors{TraceID:strings.Repeat("a",32)})
	budget,_:=json.Marshal(investigation.Budget{MaxQueries:5,MaxTokens:30000,MaxDurationSeconds:60})
	reader:=&runTestInvestigationReader{item:investigation.Investigation{
		ID:testRunID,ProjectID:"d9428888-122b-4c91-b2c5-7e4f2e7f4c11",
		InputAnchors:anchors,Budget:budget,
	}}
	events:=&runTestEventStore{}
	steps:=&runTestStepStore{}
	runner:=investigationrunner.NewService(reader,events,steps,nil,nil,nil,nil,nil)
	router:=newTestRouter(Dependencies{InvestigationRunner:runner})

	rec:=httptest.NewRecorder()
	req:=httptest.NewRequest(http.MethodPost,"/api/v1/investigations/"+testRunID+"/run",nil)
	router.ServeHTTP(rec,req)
	if rec.Code!=http.StatusOK {
		t.Fatalf("expected 200, got %d: %s",rec.Code,rec.Body.String())
	}
	var runResult investigationrunner.RunResult
	if err := json.Unmarshal(rec.Body.Bytes(), &runResult); err != nil {
		t.Fatalf("decode run response: %v", err)
	}
	if len(runResult.RunID) != 36 || runResult.CausalConclusion != "NOT_EVALUATED" ||
		runResult.Status != "BLOCKED" {
		t.Fatalf("run response must have a run ID, disclose missing connector and avoid a causal conclusion: %#v", runResult)
	}
	if len(steps.items)!=3 {
		t.Fatalf("expected each fixed tool slot to be accounted for, got %d steps",len(steps.items))
	}

	rec=httptest.NewRecorder()
	req=httptest.NewRequest(http.MethodGet,"/api/v1/investigations/"+testRunID+"/steps?limit=10&run_id="+runResult.RunID,nil)
	router.ServeHTTP(rec,req)
	if rec.Code!=http.StatusOK || !strings.Contains(rec.Body.String(),"RUNTIME_TRACE_LIST") {
		t.Fatalf("expected persisted step timeline, got %d: %s",rec.Code,rec.Body.String())
	}
	if rec.Header().Get("Cache-Control")!="no-store" {
		t.Fatal("step timeline must not be cached")
	}
	if steps.listRunID != runResult.RunID {
		t.Fatalf("step history query did not filter by the requested run ID: %q", steps.listRunID)
	}
	if len(events.kinds)!=2 || events.kinds[0]!=investigationevent.EventInvestigationRunStarted ||
		events.kinds[1]!=investigationevent.EventInvestigationRunBlocked {
		t.Fatalf("unexpected run events: %#v",events.kinds)
	}
}

func TestInvestigationRunRouteUnavailableWithoutStores(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router:=newTestRouter(Dependencies{})
	rec:=httptest.NewRecorder()
	req:=httptest.NewRequest(http.MethodPost,"/api/v1/investigations/"+testRunID+"/run",nil)
	router.ServeHTTP(rec,req)
	if rec.Code!=http.StatusNotFound {
		t.Fatalf("run route should not be advertised when unavailable, got %d",rec.Code)
	}
}
