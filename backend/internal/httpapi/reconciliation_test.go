package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/reconciliation"
)

type reconciliationRepositoryStub struct{}
func (reconciliationRepositoryStub) ListRevalidationCandidates(_ context.Context, _ string, _ int) ([]reconciliation.Item, bool, error) {
	return []reconciliation.Item{{SubjectKind:"CLAIM",ReasonCode:"SOURCE_CONTENT_CHANGED"}}, false, nil
}

func TestReconciliationRouteReturnsReadOnlyPreview(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := reconciliation.NewService(reconciliationRepositoryStub{})
	router := gin.New()
	api := router.Group("/api/v1")
	registerReconciliationRoutes(api, service)

	request := httptest.NewRequest(http.MethodGet, "/api/v1/projects/123e4567-e89b-12d3-a456-426614174000/reconciliation?limit=10", nil)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusOK { t.Fatalf("status = %d, body = %s", response.Code, response.Body.String()) }
	if response.Header().Get("Cache-Control") != "no-store" { t.Fatalf("expected no-store cache policy") }
	var report reconciliation.Report
	if err := json.Unmarshal(response.Body.Bytes(), &report); err != nil { t.Fatalf("decode response: %v", err) }
	if report.ReturnedCount != 1 || report.Items[0].ReasonCode != "SOURCE_CONTENT_CHANGED" { t.Fatalf("unexpected report: %+v", report) }
}

func TestReconciliationRouteRejectsInvalidLimit(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	registerReconciliationRoutes(router.Group("/api/v1"), reconciliation.NewService(reconciliationRepositoryStub{}))
	request := httptest.NewRequest(http.MethodGet, "/api/v1/projects/123e4567-e89b-12d3-a456-426614174000/reconciliation?limit=201", nil)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest { t.Fatalf("status = %d, want %d", response.Code, http.StatusBadRequest) }
}
