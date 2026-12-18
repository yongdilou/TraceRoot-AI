package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/investigation"
)

type fakeInvestigationRepository struct {
	item investigation.Investigation
}

func (f *fakeInvestigationRepository) Create(_ context.Context, input investigation.CreateInput, anchorsJSON, budgetJSON []byte) (investigation.Investigation, error) {
	f.item = investigation.Investigation{
		ID: "a1a18888-122b-4c91-b2c5-7e4f2e7f4c11",
		ProjectID: input.ProjectID, Title: input.Title,
		ProblemStatement: input.ProblemStatement, Status: "CREATED",
		InputAnchors: json.RawMessage(anchorsJSON), Budget: json.RawMessage(budgetJSON),
		CreatedAt: time.Now(), UpdatedAt: time.Now(),
	}
	return f.item, nil
}
func (f *fakeInvestigationRepository) GetByID(context.Context, string) (investigation.Investigation, error) {
	return f.item, nil
}

func TestInvestigationIntakeRoute(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := &fakeInvestigationRepository{}
	service := investigation.NewService(repo)
	router := NewRouter(Dependencies{InvestigationService: service})
	body := `{
		"title":"Invoice amount mismatch",
		"problem_statement":"The submitted invoice amount differs from the persisted amount.",
		"input_anchors":{"request_id":"req-42","business_id":"invoice-42","expected":"3579.84","actual":"3573.98"}
	}`
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost,
		"/api/v1/projects/d9428888-122b-4c91-b2c5-7e4f2e7f4c11/investigations",
		strings.NewReader(body))
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	if repo.item.Status != "CREATED" || repo.item.Title != "Invoice amount mismatch" {
		t.Fatalf("unexpected stored record: %#v", repo.item)
	}
	if !strings.Contains(rec.Body.String(), "a1a18888-122b-4c91-b2c5-7e4f2e7f4c11") {
		t.Fatal("response should include investigation ID")
	}
}

func TestInvestigationIntakeRejectsInvalidBudget(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := &fakeInvestigationRepository{}
	router := NewRouter(Dependencies{InvestigationService: investigation.NewService(repo)})
	body := `{
		"title":"Bug report",
		"problem_statement":"A bounded report with enough details.",
		"budget":{"max_queries":99999}
	}`
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost,
		"/api/v1/projects/d9428888-122b-4c91-b2c5-7e4f2e7f4c11/investigations",
		strings.NewReader(body))
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
}
