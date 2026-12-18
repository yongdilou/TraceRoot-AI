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

func TestHypothesisLifecycleRoutesCreateAttachTransitionAndRead(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := &fakeLifecycleRepository{}
	repo.item.ProjectID = "d9428888-122b-4c91-b2c5-7e4f2e7f4c11"
	router := NewRouter(Dependencies{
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
	router := NewRouter(Dependencies{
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
