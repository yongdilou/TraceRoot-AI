package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/investigation"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/investigationevent"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/investigationrunner"
)

func TestInvestigationDossierConsolidatesEvidenceWithoutPromotingConclusions(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const investigationID = "a1a18888-122b-4c91-b2c5-7e4f2e7f4c11"
	const projectID = "d9428888-122b-4c91-b2c5-7e4f2e7f4c11"
	const hypothesisID = "b2b28888-122b-4c91-b2c5-7e4f2e7f4c22"
	const testID = "d4d48888-122b-4c91-b2c5-7e4f2e7f4d44"
	const evidenceID = "c3c38888-122b-4c91-b2c5-7e4f2e7f4c33"
	const runID = "e5e58888-122b-4c91-b2c5-7e4f2f4e5555"

	repo := &fakeLifecycleRepository{}
	repo.item = investigation.Investigation{ID:investigationID, ProjectID:projectID, Title:"Invoice mismatch",
		ProblemStatement:"Submitted amount differs from persisted amount.", Status:"CREATED",
		CreatedAt:time.Now().UTC(), UpdatedAt:time.Now().UTC()}
	repo.hypotheses = []investigation.Hypothesis{{ID:hypothesisID, InvestigationID:investigationID, ProjectID:projectID,
		Statement:"A rounding branch changes the persisted invoice total.", Status:investigation.HypothesisProposed,
		ExpectedIfTrue:"Line values are rounded before summing.", ExpectedIfFalse:"Exact values are summed."}}
	repo.evidence = map[string][]investigation.HypothesisEvidence{hypothesisID: {{
		HypothesisID:hypothesisID, EvidenceID:evidenceID, RelationType:investigation.EvidenceSupports,
		Rationale:"The pinned source snapshot contains the branch under inspection.", AssessedByType:"ANONYMOUS",
		EvidenceType:"GIT_BLOB", ContentHash:strings.Repeat("a",64), LifecycleStatus:"ACTIVE",
		TaintLabels:[]string{"untrusted_repository_source"},
	}}}
	repo.tests = []investigation.HypothesisTest{{ID:testID,HypothesisID:hypothesisID,ProjectID:projectID,
		TestKey:"invoice.rounding.source",TestKind:investigation.HypothesisTestStaticAnalysis,
		Proposition:"Inspect the commit-pinned calculation branch.",ResultStatus:investigation.HypothesisTestPass,
		ResultNote:"The declared source inspection found the rounding branch.",PerformedByType:"ANONYMOUS"}}
	repo.testEvidence = map[string][]investigation.HypothesisTestEvidence{testID: {{
		TestID:testID,EvidenceID:evidenceID,RelationType:investigation.HypothesisTestObservedDuring,
		Rationale:"This evidence was inspected during the declared test.",EvidenceType:"GIT_BLOB",
		ContentHash:strings.Repeat("a",64),LifecycleStatus:"ACTIVE",TaintLabels:[]string{"untrusted_repository_source"},
	}}}
	event, err := investigationevent.New(investigationID,1,investigationevent.EventInvestigationCreated,
		investigationevent.ActorSystem,"api",time.Now().UTC(),"",investigationID,
		json.RawMessage(`{"project_id":"d9428888-122b-4c91-b2c5-7e4f2e7f4c11"}`),"")
	if err != nil { t.Fatalf("create audit event: %v",err) }
	events := &fakeInvestigationEventRepository{page:investigationevent.Page{Items:[]investigationevent.Event{event},NextAfter:1}}
	reader := &runTestInvestigationReader{item:repo.item}
	stepStore := &runTestStepStore{items:[]investigationrunner.Step{{
		ID:"step-1",InvestigationID:investigationID,RunID:runID,StepNo:1,ToolName:"RUNTIME_TRACE_LIST",
		Purpose:"Collect spans for the exact trace anchor.",
		OutputSummary:json.RawMessage(`{"evidence_ids":["c3c38888-122b-4c91-b2c5-7e4f2e7f4c33"]}`),Status:"SUCCEEDED",
	}}}
	runner := investigationrunner.NewService(reader,&runTestEventStore{},stepStore,nil,nil,nil,nil,nil)
	router := newTestRouter(Dependencies{InvestigationService:investigation.NewServiceWithEvents(repo,events),InvestigationRunner:runner})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet,"/api/v1/investigations/"+investigationID+"/dossier",nil)
	router.ServeHTTP(rec,req)
	if rec.Code != http.StatusOK { t.Fatalf("expected 200, got %d: %s",rec.Code,rec.Body.String()) }
	if rec.Header().Get("Cache-Control") != "no-store" { t.Fatal("dossier must not be cached") }
	var report investigationDossier
	if err := json.Unmarshal(rec.Body.Bytes(),&report); err != nil { t.Fatalf("decode dossier: %v",err) }
	if report.SchemaVersion!="traceroot.investigation-dossier.v1" || len(report.Hypotheses)!=1 || len(report.Hypotheses[0].Tests)!=1 {
		t.Fatalf("unexpected dossier structure: %#v",report)
	}
	if report.Hypotheses[0].Status!=investigation.HypothesisProposed || report.Hypotheses[0].Tests[0].ResultStatus!=investigation.HypothesisTestPass {
		t.Fatal("report must preserve assessments without promoting them")
	}
	if report.EventLedger.VerificationStatus!="VERIFIED" { t.Fatalf("expected VERIFIED chain, got %q",report.EventLedger.VerificationStatus) }
	if len(report.Runs)!=1 || report.Runs[0].RunID!=runID || !containsString(report.Runs[0].CollectedEvidenceIDs,evidenceID) {
		t.Fatalf("run grouping failed: %#v",report.Runs)
	}
	if len(report.EvidenceManifest)!=1 || !report.EvidenceManifest[0].MetadataAvailable || len(report.EvidenceManifest[0].References)!=3 {
		t.Fatalf("evidence de-duplication/provenance failed: %#v",report.EvidenceManifest)
	}
	if report.Investigation.Status!="CREATED" { t.Fatal("dossier generation must not mutate investigation status") }
}

func TestInvestigationDossierRouteRequiresExistingLifecycleCapabilities(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router:=newTestRouter(Dependencies{InvestigationService:investigation.NewService(&fakeInvestigationRepository{})})
	rec:=httptest.NewRecorder()
	req:=httptest.NewRequest(http.MethodGet,"/api/v1/investigations/a1a18888-122b-4c91-b2c5-7e4f2e7f4c11/dossier",nil)
	router.ServeHTTP(rec,req)
	if rec.Code!=http.StatusNotFound { t.Fatalf("expected unavailable route, got %d",rec.Code) }
}
