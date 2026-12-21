package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/investigation"
)

type fakeLifecycleRepository struct {
	fakeInvestigationRepository
	hypotheses []investigation.Hypothesis
	evidence   map[string][]investigation.HypothesisEvidence
	tests []investigation.HypothesisTest
	testEvidence map[string][]investigation.HypothesisTestEvidence
}

func (f *fakeLifecycleRepository) CreateHypothesis(_ context.Context, investigationID string, input investigation.CreateHypothesisInput) (investigation.Hypothesis, error) {
	item := investigation.Hypothesis{
		ID: "b2b28888-122b-4c91-b2c5-7e4f2e7f4c22", InvestigationID: investigationID,
		ProjectID: f.item.ProjectID, Statement: input.Statement, Status: investigation.HypothesisProposed,
		ExpectedIfTrue: input.ExpectedIfTrue, ExpectedIfFalse: input.ExpectedIfFalse,
		FalsificationConditions: input.FalsificationConditions,
		AlternativeExplanations: input.AlternativeExplanations,
	}
	f.hypotheses = append(f.hypotheses, item)
	return item, nil
}

func (f *fakeLifecycleRepository) AttachHypothesisEvidence(_ context.Context, _, hypothesisID string, input investigation.AttachEvidenceInput) (investigation.HypothesisEvidence, error) {
	item := investigation.HypothesisEvidence{
		HypothesisID: hypothesisID, EvidenceID: input.EvidenceID, RelationType: input.RelationType,
		Rationale: input.Rationale, AssessedByType: "ANONYMOUS", EvidenceType: "ELASTICSEARCH_LOG",
		ContentHash: strings.Repeat("a", 64), LifecycleStatus: "ACTIVE",
		TaintLabels: []string{"untrusted_runtime_log"},
	}
	if f.evidence == nil {
		f.evidence = make(map[string][]investigation.HypothesisEvidence)
	}
	f.evidence[hypothesisID] = append(f.evidence[hypothesisID], item)
	return item, nil
}

func (f *fakeLifecycleRepository) UpdateHypothesisStatus(_ context.Context, _, hypothesisID string, next investigation.HypothesisStatus, _ string) (investigation.Hypothesis, error) {
	for i := range f.hypotheses {
		if f.hypotheses[i].ID == hypothesisID {
			if !investigation.CanTransitionHypothesisStatus(f.hypotheses[i].Status, next) {
				return investigation.Hypothesis{}, investigation.ErrInvalidTransition
			}
			f.hypotheses[i].Status = next
			return f.hypotheses[i], nil
		}
	}
	return investigation.Hypothesis{}, investigation.ErrHypothesisNotFound
}

func (f *fakeLifecycleRepository) ListHypotheses(context.Context, string) ([]investigation.Hypothesis, error) {
	return f.hypotheses, nil
}

func (f *fakeLifecycleRepository) ListHypothesisEvidence(_ context.Context, _, hypothesisID string) ([]investigation.HypothesisEvidence, error) {
	return f.evidence[hypothesisID], nil
}


func (f *fakeLifecycleRepository) CreateHypothesisTest(_ context.Context, _, hypothesisID string, input investigation.CreateHypothesisTestInput) (investigation.HypothesisTest, error) {
	item := investigation.HypothesisTest{
		ID: "d4d48888-122b-4c91-b2c5-7e4f2e7f4d44", HypothesisID: hypothesisID,
		ProjectID: f.item.ProjectID, TestKey: input.TestKey, TestKind: input.TestKind,
		Proposition: input.Proposition, ExpectedIfTrue: input.ExpectedIfTrue,
		ExpectedIfFalse: input.ExpectedIfFalse, ResultStatus: investigation.HypothesisTestNotRun,
		Method: input.Method, PerformedByType: "ANONYMOUS",
	}
	f.tests = append(f.tests, item)
	return item, nil
}

func (f *fakeLifecycleRepository) RecordHypothesisTestResult(_ context.Context, _, hypothesisID, testID string, input investigation.RecordHypothesisTestResultInput) (investigation.HypothesisTest, error) {
	for i := range f.tests {
		if f.tests[i].ID == testID && f.tests[i].HypothesisID == hypothesisID {
			if f.tests[i].ResultStatus != investigation.HypothesisTestNotRun {
				return investigation.HypothesisTest{}, investigation.ErrHypothesisTestAlreadyRecorded
			}
			f.tests[i].ResultStatus = input.ResultStatus
			f.tests[i].ResultNote = input.ResultNote
			f.tests[i].PerformedByType = "ANONYMOUS"
			f.tests[i].PerformedAt = "2026-12-18T00:00:00Z"
			return f.tests[i], nil
		}
	}
	return investigation.HypothesisTest{}, investigation.ErrHypothesisTestNotFound
}

func (f *fakeLifecycleRepository) AttachHypothesisTestEvidence(_ context.Context, _, hypothesisID, testID string, input investigation.AttachHypothesisTestEvidenceInput) (investigation.HypothesisTestEvidence, error) {
	found := false
	for _, test := range f.tests {
		if test.ID == testID && test.HypothesisID == hypothesisID { found = true; break }
	}
	if !found { return investigation.HypothesisTestEvidence{}, investigation.ErrHypothesisTestNotFound }
	item := investigation.HypothesisTestEvidence{
		TestID: testID, EvidenceID: input.EvidenceID, RelationType: input.RelationType,
		Rationale: input.Rationale, EvidenceType: "GIT_BLOB", ContentHash: strings.Repeat("d",64),
		LifecycleStatus: "ACTIVE", TaintLabels: []string{"untrusted_repository_source"},
	}
	if f.testEvidence == nil { f.testEvidence = make(map[string][]investigation.HypothesisTestEvidence) }
	f.testEvidence[testID] = append(f.testEvidence[testID], item)
	return item, nil
}

func (f *fakeLifecycleRepository) ListHypothesisTests(_ context.Context, _, hypothesisID string) ([]investigation.HypothesisTestDetail, error) {
	items := make([]investigation.HypothesisTestDetail, 0)
	for _, test := range f.tests {
		if test.HypothesisID == hypothesisID {
			evidence := f.testEvidence[test.ID]
			if evidence == nil { evidence = []investigation.HypothesisTestEvidence{} }
			items = append(items, investigation.HypothesisTestDetail{HypothesisTest:test, Evidence:evidence})
		}
	}
	return items, nil
}

func TestHypothesisLifecycleRoutesCreateAttachTransitionAndRead(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := &fakeLifecycleRepository{}
	repo.item.ProjectID = "d9428888-122b-4c91-b2c5-7e4f2e7f4c11"
	router := newTestRouter(Dependencies{
		InvestigationService: investigation.NewServiceWithEvents(repo, nil),
	})
	investigationID := "a1a18888-122b-4c91-b2c5-7e4f2e7f4c11"
	hypothesisID := "b2b28888-122b-4c91-b2c5-7e4f2e7f4c22"

	body := `{"statement":"The empty identifier list skips the repository filter.","expected_if_true":"No identifier predicate is present.","expected_if_false":"The identifier predicate remains present.","falsification_conditions":["A predicate is visible in the actual query."]}`
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/investigations/"+investigationID+"/hypotheses", strings.NewReader(body))
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}

	body = `{"evidence_id":"c3c38888-122b-4c91-b2c5-7e4f2e7f4c33","relation_type":"CONTRADICTS","rationale":"The code path keeps the predicate."}`
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/v1/investigations/"+investigationID+"/hypotheses/"+hypothesisID+"/evidence", strings.NewReader(body))
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "untrusted_runtime_log") {
		t.Fatalf("expected evidence with taint labels, got %d: %s", rec.Code, rec.Body.String())
	}

	body = `{"status":"INVESTIGATING"}`
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPatch, "/api/v1/investigations/"+investigationID+"/hypotheses/"+hypothesisID+"/status", strings.NewReader(body))
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "INVESTIGATING") {
		t.Fatalf("expected transition, got %d: %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/investigations/"+investigationID+"/hypotheses", nil)
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "CONTRADICTS") {
		t.Fatalf("expected hypothesis detail, got %d: %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("investigation report must not be cached")
	}
}

func TestHypothesisLifecycleRoutesRemainUnavailableWithoutRepositorySupport(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := newTestRouter(Dependencies{
		InvestigationService: investigation.NewService(&fakeInvestigationRepository{}),
	})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet,
		"/api/v1/investigations/a1a18888-122b-4c91-b2c5-7e4f2e7f4c11/hypotheses", nil)
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected route not to be registered, got %d", rec.Code)
	}
}

func TestHypothesisTestRoutesCreateRecordAttachAndList(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := &fakeLifecycleRepository{}
	repo.item.ProjectID = "d9428888-122b-4c91-b2c5-7e4f2e7f4c11"
	repo.hypotheses = []investigation.Hypothesis{{
		ID: "b2b28888-122b-4c91-b2c5-7e4f2e7f4c22",
		Status: investigation.HypothesisProposed,
	}}
	router := newTestRouter(Dependencies{
		InvestigationService: investigation.NewServiceWithEvents(repo, nil),
	})
	investigationID := "a1a18888-122b-4c91-b2c5-7e4f2e7f4c11"
	hypothesisID := "b2b28888-122b-4c91-b2c5-7e4f2e7f4c22"
	testID := "d4d48888-122b-4c91-b2c5-7e4f2e7f4d44"

	body := `{"test_key":"invoice.amount.static","test_kind":"STATIC_ANALYSIS","proposition":"Inspect the current invoice total calculation branch.","expected_if_true":"The line calculation path explains the discrepancy.","expected_if_false":"The line calculation path does not explain the discrepancy.","method":{"commit_pinned":true}}`
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/investigations/"+investigationID+"/hypotheses/"+hypothesisID+"/tests", strings.NewReader(body))
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), "NOT_RUN") || !strings.Contains(rec.Body.String(), "ANONYMOUS") {
		t.Fatalf("expected a NOT_RUN anonymous test definition, got %d: %s", rec.Code, rec.Body.String())
	}

	body = `{"result_status":"PASS","result_note":"The source branch matches the stated expected observation."}`
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPatch, "/api/v1/investigations/"+investigationID+"/hypotheses/"+hypothesisID+"/tests/"+testID+"/result", strings.NewReader(body))
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "PASS") {
		t.Fatalf("expected a recorded PASS result, got %d: %s", rec.Code, rec.Body.String())
	}
	if repo.hypotheses[0].Status != investigation.HypothesisProposed {
		t.Fatalf("recording a test result must not change the hypothesis status: %s", repo.hypotheses[0].Status)
	}

	body = `{"evidence_id":"c3c38888-122b-4c91-b2c5-7e4f2e7f4c33","relation_type":"OBSERVED_DURING","rationale":"This pinned source snapshot was inspected during the test."}`
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/v1/investigations/"+investigationID+"/hypotheses/"+hypothesisID+"/tests/"+testID+"/evidence", strings.NewReader(body))
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), "untrusted_repository_source") {
		t.Fatalf("expected a taint-preserving evidence link, got %d: %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/investigations/"+investigationID+"/hypotheses/"+hypothesisID+"/tests", nil)
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "OBSERVED_DURING") || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("expected test and evidence detail, got %d: %s", rec.Code, rec.Body.String())
	}

	body = `{"result_status":"FAIL","result_note":"A second result must not overwrite the first."}`
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPatch, "/api/v1/investigations/"+investigationID+"/hypotheses/"+hypothesisID+"/tests/"+testID+"/result", strings.NewReader(body))
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "HYPOTHESIS_TEST_RESULT_IMMUTABLE") {
		t.Fatalf("expected immutable result rejection, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHypothesisTestRoutesRemainUnavailableWithoutTestRepository(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := newTestRouter(Dependencies{
		InvestigationService: investigation.NewService(&fakeInvestigationRepository{}),
	})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet,
		"/api/v1/investigations/a1a18888-122b-4c91-b2c5-7e4f2e7f4c11/hypotheses/b2b28888-122b-4c91-b2c5-7e4f2e7f4c22/tests", nil)
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected test routes to remain unregistered, got %d", rec.Code)
	}
}
