package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/runtimetrace"
)

type fakeRuntimeTraceStore struct {
	inserted []runtimetrace.Span
	filter runtimetrace.SpanFilter
}

func (s *fakeRuntimeTraceStore) InsertTraceEvidence(_ context.Context, _ string, spans []runtimetrace.Span) (runtimetrace.IngestResult, error) {
	s.inserted = append([]runtimetrace.Span(nil), spans...)
	return runtimetrace.IngestResult{EvidenceID:"evidence-otel-1", IngestedSpans:len(spans)}, nil
}
func (s *fakeRuntimeTraceStore) ListRuntimeSpans(_ context.Context, filter runtimetrace.SpanFilter) ([]runtimetrace.SpanView, error) {
	s.filter = filter
	return []runtimetrace.SpanView{{TraceID:filter.TraceID}}, nil
}

const otlpHTTPFixture = `{"resourceSpans":[{"resource":{"attributes":[{"key":"service.name","value":{"stringValue":"orders"}}]},"scopeSpans":[{"spans":[{"traceId":"0123456789abcdef0123456789abcdef","spanId":"0123456789abcdef","name":"GET /orders","kind":2,"startTimeUnixNano":"1766000000000000000","endTimeUnixNano":"1766000000000000100","status":{"code":1}}]}]}]}`

func TestOTLPHTTPRouteIngestsJSONAndReturnsEvidenceHeader(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := &fakeRuntimeTraceStore{}
	router := newTestRouter(Dependencies{RuntimeTraces:runtimetrace.NewService(store)})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/otel/v1/traces", strings.NewReader(otlpHTTPFixture))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-TraceRoot-Project-ID", "d9428888-122b-4c91-b2c5-7e4f2e7f4c11")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK { t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String()) }
	if rec.Header().Get("X-TraceRoot-Evidence-ID") != "evidence-otel-1" || len(store.inserted) != 1 {
		t.Fatalf("trace evidence header/store mismatch: headers=%v stored=%d", rec.Header(), len(store.inserted))
	}
}

func TestOTLPHTTPRouteRejectsNonJSONAndMissingProject(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := &fakeRuntimeTraceStore{}
	router := newTestRouter(Dependencies{RuntimeTraces:runtimetrace.NewService(store)})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/otel/v1/traces", strings.NewReader(otlpHTTPFixture))
	req.Header.Set("Content-Type", "application/x-protobuf")
	req.Header.Set("X-TraceRoot-Project-ID", "d9428888-122b-4c91-b2c5-7e4f2e7f4c11")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnsupportedMediaType { t.Fatalf("expected 415, got %d", rec.Code) }

	req = httptest.NewRequest(http.MethodPost, "/api/v1/otel/v1/traces", strings.NewReader(otlpHTTPFixture))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest { t.Fatalf("expected 400 for missing project header, got %d", rec.Code) }
	if len(store.inserted) != 0 { t.Fatal("invalid requests must not persist spans") }
}

func TestRuntimeSpanQueryRequiresAnchor(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := &fakeRuntimeTraceStore{}
	router := newTestRouter(Dependencies{RuntimeTraces:runtimetrace.NewService(store)})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/d9428888-122b-4c91-b2c5-7e4f2e7f4c11/runtime-spans", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest { t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String()) }
}
