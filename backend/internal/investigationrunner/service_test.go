package investigationrunner

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/codegraph"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/investigation"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/investigationevent"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/logsearch"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/repository"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/runtimetrace"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/sourcecode"
)

const (
	runID = "a1a18888-122b-4c91-b2c5-7e4f2e7f4c11"
	projectID = "d9428888-122b-4c91-b2c5-7e4f2e7f4c11"
	repositoryID = "e2b28888-122b-4c91-b2c5-7e4f2e7f4c22"
)

type fakeInvestigationReader struct {
	item investigation.Investigation
	err error
}
func (f *fakeInvestigationReader) GetByID(context.Context, string) (investigation.Investigation, error) {
	return f.item, f.err
}

type fakeEventAppender struct {
	kinds []investigationevent.EventType
	err error
}
func (f *fakeEventAppender) Append(_ context.Context, id string, kind investigationevent.EventType,
	_ investigationevent.ActorType, _, _, _ string, _ []byte) (investigationevent.Event, error) {
	f.kinds = append(f.kinds, kind)
	return investigationevent.Event{InvestigationID:id, EventType:kind}, f.err
}

type fakeStepStore struct { items []Step }
func (f *fakeStepStore) AppendStep(_ context.Context, _ string, item Step) (Step, error) {
	item.StepNo = len(f.items)+1
	item.ID = "step-" + string(rune('0'+item.StepNo))
	f.items = append(f.items,item)
	return item,nil
}
func (f *fakeStepStore) ListSteps(context.Context,string,string,int)([]Step,error){return f.items,nil}

type fakeLogSearcher struct {
	input logsearch.SearchInput
	response logsearch.SearchResponse
	err error
	calls int
}
func (f *fakeLogSearcher) Search(_ context.Context, input logsearch.SearchInput)(logsearch.SearchResponse,error){
	f.calls++
	f.input=input
	return f.response,f.err
}

type fakeTraceReader struct {
	filter runtimetrace.SpanFilter
	page runtimetrace.SpanPage
	err error
	calls int
}
func (f *fakeTraceReader) List(_ context.Context, filter runtimetrace.SpanFilter)(runtimetrace.SpanPage,error){
	f.calls++
	f.filter=filter
	return f.page,f.err
}

type fakeCodeGraph struct { calls int; chain codegraph.CallChain }
func (f *fakeCodeGraph) TraceCallChain(context.Context,string,string,string,int,int)(codegraph.CallChain,error){
	f.calls++
	return f.chain,nil
}
type fakeSourceReader struct {
	calls int
	paths []string
}
func (f *fakeSourceReader) ReadFile(_ context.Context,_ string,commitSHA,path string)(sourcecode.File,error){
	f.calls++
	f.paths=append(f.paths,path)
	return sourcecode.File{EvidenceID:"source-"+path,Path:path,CommitSHA:commitSHA},nil
}
type fakeRepositoryReader struct { item repository.Repository; err error; calls int }
func (f *fakeRepositoryReader) GetByID(context.Context,string)(repository.Repository,error){
	f.calls++
	return f.item,f.err
}

func makeInvestigation(anchors investigation.Anchors, budget investigation.Budget) investigation.Investigation {
	anchorJSON,_:=json.Marshal(anchors)
	budgetJSON,_:=json.Marshal(budget)
	return investigation.Investigation{
		ID:runID, ProjectID:projectID,
		InputAnchors:anchorJSON, Budget:budgetJSON,
	}
}
func defaultBudget() investigation.Budget {
	return investigation.Budget{MaxQueries:10,MaxTokens:30000,MaxDurationSeconds:60}
}

func TestRunCollectsOnlyExplicitLogAndTraceEvidence(t *testing.T) {
	now:=time.Now().UTC()
	anchors:=investigation.Anchors{
		RequestID:"req-42",TraceID:strings.Repeat("a",32),
		LogIndex:"app-logs",LogFrom:now.Add(-5*time.Minute).Format(time.RFC3339Nano),
		LogTo:now.Format(time.RFC3339Nano),DeploymentID:"deploy-1",
	}
	inv:=&fakeInvestigationReader{item:makeInvestigation(anchors,defaultBudget())}
	events:=&fakeEventAppender{}
	steps:=&fakeStepStore{}
	logs:=&fakeLogSearcher{response:logsearch.SearchResponse{
		Took:8,Total:1,Events:[]logsearch.Event{{EvidenceID:"log-evidence-1"}},
	}}
	traces:=&fakeTraceReader{page:runtimetrace.SpanPage{Items:[]runtimetrace.SpanView{{
		EvidenceID:"trace-evidence-1",SymbolMatchStatus:"RESOLVED",SnapshotMatchStatus:"RESOLVED",
	}}}}
	runner:=NewService(inv,events,steps,logs,traces,nil,nil,nil)

	got,err:=runner.Run(context.Background(),runID,"req-http")
	if err!=nil {t.Fatal(err)}
	if got.Status!="INCONCLUSIVE" || got.CausalConclusion!="NOT_EVALUATED" {
		t.Fatalf("run must preserve epistemic uncertainty: %#v",got)
	}
	if len(got.RunID)!=36 { t.Fatalf("run must have a UUID correlation ID: %q",got.RunID) }
	if got.Budget.QueriesUsed!=2 || logs.calls!=1 || traces.calls!=1 {
		t.Fatalf("unexpected connector budget/calls: budget=%#v logs=%d traces=%d",got.Budget,logs.calls,traces.calls)
	}
	if logs.input.Index!="app-logs" || logs.input.DeploymentID!="deploy-1" || logs.input.From!=anchors.LogFrom || logs.input.To!=anchors.LogTo {
		t.Fatalf("log search did not use the persisted explicit scope: %#v",logs.input)
	}
	if traces.filter.TraceID!=anchors.TraceID || traces.filter.ProjectID!=projectID {
		t.Fatalf("trace query was not project scoped: %#v",traces.filter)
	}
	if len(got.EvidenceIDs)!=2 || got.EvidenceIDs[0]!="trace-evidence-1" || got.EvidenceIDs[1]!="log-evidence-1" {
		t.Fatalf("unexpected evidence collection: %#v",got.EvidenceIDs)
	}
	for _, step := range got.Steps {
		if step.RunID != got.RunID { t.Fatalf("step %d is not associated with this run: %q",step.StepNo,step.RunID) }
	}
	if len(got.Steps)!=3 || len(steps.items)!=3 {
		t.Fatalf("expected two executions and one explicit skip, got %#v",got.Steps)
	}
	if len(events.kinds)!=2 || events.kinds[0]!=investigationevent.EventInvestigationRunStarted ||
		events.kinds[1]!=investigationevent.EventInvestigationRunInconclusive {
		t.Fatalf("unexpected run lifecycle events: %#v",events.kinds)
	}
}

func TestRunRefusesCrossProjectRepositoryBeforeCodeQuery(t *testing.T) {
	anchors:=investigation.Anchors{
		RepositoryID:repositoryID,CommitSHA:strings.Repeat("b",40),SymbolKey:"invoice.Service.Compute",
	}
	inv:=&fakeInvestigationReader{item:makeInvestigation(anchors,defaultBudget())}
	repos:=&fakeRepositoryReader{item:repository.Repository{ID:repositoryID,ProjectID:"f8428888-122b-4c91-b2c5-7e4f2e7f4c33"}}
	graph:=&fakeCodeGraph{}
	source:=&fakeSourceReader{}
	steps:=&fakeStepStore{}
	runner:=NewService(inv,&fakeEventAppender{},steps,nil,nil,graph,source,repos)

	got,err:=runner.Run(context.Background(),runID,"req-http")
	if err!=nil {t.Fatal(err)}
	if got.Status!="BLOCKED" || repos.calls!=1 || graph.calls!=0 || source.calls!=0 {
		t.Fatalf("cross-project source access was not blocked: result=%#v repo=%d graph=%d source=%d",
			got,repos.calls,graph.calls,source.calls)
	}
	if !strings.Contains(string(steps.items[2].OutputSummary),"REPOSITORY_PROJECT_MISMATCH") {
		t.Fatalf("expected explicit scope-mismatch reason, got %s",steps.items[2].OutputSummary)
	}
}

func TestRunEnforcesQueryBudgetAndDoesNotGuessLogWindow(t *testing.T) {
	now:=time.Now().UTC()
	anchors:=investigation.Anchors{
		TraceID:strings.Repeat("c",32),
		LogIndex:"app-logs",LogFrom:now.Add(-time.Minute).Format(time.RFC3339),
		LogTo:now.Format(time.RFC3339),RequestID:"req-budget",
	}
	budget:=defaultBudget()
	budget.MaxQueries=1
	inv:=&fakeInvestigationReader{item:makeInvestigation(anchors,budget)}
	steps:=&fakeStepStore{}
	traces:=&fakeTraceReader{page:runtimetrace.SpanPage{Items:[]runtimetrace.SpanView{}}}
	logs:=&fakeLogSearcher{}
	runner:=NewService(inv,&fakeEventAppender{},steps,logs,traces,nil,nil,nil)

	got,err:=runner.Run(context.Background(),runID,"req-http")
	if err!=nil {t.Fatal(err)}
	if got.Budget.QueriesUsed!=1 || traces.calls!=1 || logs.calls!=0 {
		t.Fatalf("query budget exceeded: %#v logs=%d traces=%d",got.Budget,logs.calls,traces.calls)
	}
	if !strings.Contains(string(steps.items[1].OutputSummary),"QUERY_BUDGET_EXHAUSTED") {
		t.Fatalf("log search should be blocked by query budget: %s",steps.items[1].OutputSummary)
	}
}

func TestRunReturnsErrorWhenAuditStartCannotBeWritten(t *testing.T) {
	inv:=&fakeInvestigationReader{item:makeInvestigation(investigation.Anchors{},defaultBudget())}
	events:=&fakeEventAppender{err:errors.New("event store unavailable")}
	steps:=&fakeStepStore{}
	runner:=NewService(inv,events,steps,nil,nil,nil,nil,nil)
	if _,err:=runner.Run(context.Background(),runID,"req-http");err==nil {
		t.Fatal("run must not execute tools when the start audit event cannot be persisted")
	}
	if len(steps.items)!=0 {t.Fatal("steps were recorded without a start event")}
}

func TestRunReadsAtMostThreeFilesFromSameProjectPinnedCallChain(t *testing.T) {
	anchors:=investigation.Anchors{
		RepositoryID:repositoryID,
		CommitSHA:strings.Repeat("d",40),
		SymbolKey:"invoice.Service.Compute",
	}
	inv:=&fakeInvestigationReader{item:makeInvestigation(anchors,defaultBudget())}
	repos:=&fakeRepositoryReader{item:repository.Repository{ID:repositoryID,ProjectID:projectID}}
	graph:=&fakeCodeGraph{chain:codegraph.CallChain{
		Root:codegraph.Symbol{QualifiedName:"invoice.Service.Compute",Path:"backend/invoice/service.go"},
		Nodes:[]codegraph.Symbol{
			{Path:"backend/invoice/service.go"},
			{Path:"backend/invoice/repository.go"},
			{Path:"backend/invoice/model.go"},
			{Path:"backend/invoice/money.go"},
		},
		Edges:[]codegraph.Edge{{RelationType:"CALLS"}},
		MaxDepth:6,MaxNodes:50,
	}}
	source:=&fakeSourceReader{}
	steps:=&fakeStepStore{}
	runner:=NewService(inv,&fakeEventAppender{},steps,nil,nil,graph,source,repos)

	got,err:=runner.Run(context.Background(),runID,"req-http")
	if err!=nil {t.Fatal(err)}
	if got.Status!="INCONCLUSIVE" || got.CausalConclusion!="NOT_EVALUATED" {
		t.Fatalf("source retrieval must not be promoted into a causal conclusion: %#v",got)
	}
	if repos.calls!=1 || graph.calls!=1 || source.calls!=3 {
		t.Fatalf("unexpected connector call counts: repo=%d graph=%d source=%d",repos.calls,graph.calls,source.calls)
	}
	wantPaths:=[]string{"backend/invoice/service.go","backend/invoice/repository.go","backend/invoice/model.go"}
	if len(source.paths)!=len(wantPaths) {t.Fatalf("unexpected file paths: %#v",source.paths)}
	for i,want:=range wantPaths {
		if source.paths[i]!=want {t.Fatalf("source file %d: got %q, want %q",i,source.paths[i],want)}
	}
	if got.Budget.QueriesUsed!=4 {
		t.Fatalf("code graph plus three source reads should consume four queries, got %#v",got.Budget)
	}
	if len(got.EvidenceIDs)!=3 || len(got.Steps)!=6 {
		t.Fatalf("unexpected collected evidence or step history: evidence=%#v steps=%#v",got.EvidenceIDs,got.Steps)
	}
	for _,step:=range got.Steps {
		if step.RunID!=got.RunID {t.Fatalf("step %d is linked to another run",step.StepNo)}
	}
}

func TestRunRejectsMalformedPersistedAnchorsBeforeAuditOrConnectorCalls(t *testing.T) {
	anchors:=investigation.Anchors{TraceID:"not-a-trace-id"}
	inv:=&fakeInvestigationReader{item:makeInvestigation(anchors,defaultBudget())}
	events:=&fakeEventAppender{}
	steps:=&fakeStepStore{}
	traces:=&fakeTraceReader{}
	runner:=NewService(inv,events,steps,nil,traces,nil,nil,nil)
	if _,err:=runner.Run(context.Background(),runID,"req-http");err==nil {
		t.Fatal("malformed persisted anchors must be rejected")
	}
	if len(events.kinds)!=0 || len(steps.items)!=0 || traces.calls!=0 {
		t.Fatalf("invalid persisted scope reached audit or connector execution: events=%#v steps=%#v traces=%d",events.kinds,steps.items,traces.calls)
	}
}

func TestNewUUIDProducesRFC4122V4Identifier(t *testing.T) {
	value, err := newUUID()
	if err != nil {
		t.Fatal(err)
	}
	if !isUUID(value) || value[14] != '4' {
		t.Fatalf("expected an RFC 4122 version 4 UUID, got %q", value)
	}
	switch value[19] {
	case '8', '9', 'a', 'b':
	default:
		t.Fatalf("UUID variant bits are invalid: %q", value)
	}
}
