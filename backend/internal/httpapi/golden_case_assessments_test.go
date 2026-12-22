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

	"github.com/yongdilou/TraceRoot-AI/backend/internal/authn"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/goldenassessment"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/goldencase"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/investigation"
)

type fakeGoldenCaseAssessmentRepository struct {
	items []goldenassessment.Assessment
	recordCalls int
}

func (f *fakeGoldenCaseAssessmentRepository) Record(_ context.Context, input goldenassessment.RecordInput) (goldenassessment.Assessment, error) {
	f.recordCalls++
	item := goldenassessment.Assessment{
		ID: "c8c88888-122b-4c91-b2c5-7e4f2e7f4c88",
		InvestigationID: input.InvestigationID,
		ProjectID: "d9428888-122b-4c91-b2c5-7e4f2e7f4c11",
		CaseID: input.CaseID, CheckID: input.CheckID,
		RevisionNo: len(f.items)+1, Status: input.Status, Rationale: input.Rationale,
		ActorSubject: input.ActorSubject, RequestID: input.RequestID,
	}
	if input.Evidence == nil { item.Evidence = []goldenassessment.EvidenceLink{} }
	f.items = append(f.items, item)
	return item, nil
}

func (f *fakeGoldenCaseAssessmentRepository) ListLatest(_ context.Context, _, _ string) ([]goldenassessment.Assessment, error) {
	return f.items, nil
}

func TestGoldenCaseAssessmentRouteRequiresAuthenticatedPrincipalAndRecordsActor(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := &fakeLifecycleRepository{}
	repo.item = investigation.Investigation{
		ID: "a1a18888-122b-4c91-b2c5-7e4f2e7f4c11",
		ProjectID: "d9428888-122b-4c91-b2c5-7e4f2e7f4c11",
		Title: "Invoice mismatch", ProblemStatement: "Persisted amount differs from submitted amount.",
		CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
	catalog, err := goldencase.LoadCatalog()
	if err != nil { t.Fatal(err) }
	store := &fakeGoldenCaseAssessmentRepository{}
	service := goldenassessment.NewService(store, investigation.NewService(repo), catalog)
	router := gin.New()
	router.Use(RequestID(), func(c *gin.Context) {
		c.Set("authn_principal", authn.Principal{Subject: "issuer|reviewer-1"})
		c.Next()
	})
	api := router.Group("/api/v1")
	registerGoldenCaseAssessmentRoutes(api, service)

	body := `{"case_id":"invoice-amount-recalculation","check_id":"currency_minor_units","status":"PASS","rationale":"The currency scale and minor-unit conversion were inspected.","evidence":[{"evidence_id":"c3c38888-122b-4c91-b2c5-7e4f2e7f4c33","relation_type":"SUPPORTS","rationale":"This source snapshot supports the recorded currency normalization check."}]}`
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/investigations/"+repo.item.ID+"/golden-case-check-assessments", strings.NewReader(body))
	req.Header.Set("X-Request-ID", "assessment-test-1")
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated { t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String()) }
	if store.recordCalls != 1 || store.items[0].ActorSubject != "issuer|reviewer-1" {
		t.Fatalf("assessment must record verified principal from auth context: %+v", store.items)
	}
	if store.items[0].RequestID != "assessment-test-1" {
		t.Fatalf("request ID correlation not preserved: %+v", store.items[0])
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("assessment writes must return no-store")
	}

	read := httptest.NewRecorder()
	readReq := httptest.NewRequest(http.MethodGet,
		"/api/v1/investigations/"+repo.item.ID+"/golden-case-check-assessments?case_id=invoice-amount-recalculation", nil)
	router.ServeHTTP(read, readReq)
	if read.Code != http.StatusOK || !strings.Contains(read.Body.String(), "currency_minor_units") {
		t.Fatalf("expected latest assessment read, got %d: %s", read.Code, read.Body.String())
	}
	var payload struct { Items []goldenassessment.Assessment `json:"items"` }
	if err := json.Unmarshal(read.Body.Bytes(), &payload); err != nil { t.Fatal(err) }
	if len(payload.Items) != 1 || payload.Items[0].Status != goldenassessment.StatusPass {
		t.Fatalf("unexpected latest assessment: %+v", payload.Items)
	}
}

func TestGoldenCaseAssessmentRouteRejectsUnknownCaseCheck(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := &fakeLifecycleRepository{}
	repo.item.ID = "a1a18888-122b-4c91-b2c5-7e4f2e7f4c11"
	repo.item.ProjectID = "d9428888-122b-4c91-b2c5-7e4f2e7f4c11"
	catalog, err := goldencase.LoadCatalog()
	if err != nil { t.Fatal(err) }
	store := &fakeGoldenCaseAssessmentRepository{}
	service := goldenassessment.NewService(store, investigation.NewService(repo), catalog)
	router := gin.New()
	router.Use(func(c *gin.Context) { c.Set("authn_principal", authn.Principal{Subject:"operator-1"}); c.Next() })
	registerGoldenCaseAssessmentRoutes(router.Group("/api/v1"), service)

	body := `{"case_id":"invoice-amount-recalculation","check_id":"invented_check","status":"PASS","rationale":"This request should be rejected before persistence.","evidence":[]}`
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/investigations/"+repo.item.ID+"/golden-case-check-assessments", strings.NewReader(body))
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound { t.Fatalf("expected 404, got %d: %s", rec.Code, rec.Body.String()) }
	if store.recordCalls != 0 { t.Fatal("unknown manifest check must not reach persistence") }
}
