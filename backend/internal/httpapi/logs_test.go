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
	"github.com/yongdilou/TraceRoot-AI/backend/internal/elasticsearch"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/logsearch"
)

type fakeLogSearcher struct {
	index string
	query []byte
	result elasticsearch.SearchResult
}

func (f *fakeLogSearcher) Search(_ context.Context, index string, query []byte) (elasticsearch.SearchResult, error) {
	f.index, f.query = index, append([]byte(nil), query...)
	return f.result, nil
}

type fakeEvidenceRecorder struct {
	called int
	source map[string]any
}

func (f *fakeEvidenceRecorder) CreateLogEvidence(_ context.Context, _ string, hit elasticsearch.Hit, _ logsearch.NormalizedSearch) (string, error) {
	f.called++
	f.source = hit.Source
	return "evidence-123", nil
}

func TestLogSearchRoutePersistsRedactedEvidence(t *testing.T) {
	gin.SetMode(gin.TestMode)
	searcher := &fakeLogSearcher{result: elasticsearch.SearchResult{
		Took: 4, Total: 1,
		Hits: []elasticsearch.Hit{{
			Index: "app-logs-2026", ID: "doc-1",
			Source: map[string]any{
				"@timestamp": "2026-12-18T10:00:00Z",
				"request_id": "req-1",
				"message": "invoice update",
				"customer_email": "private@example.test",
			},
		}},
	}}
	recorder := &fakeEvidenceRecorder{}
	logs := logsearch.NewService(searcher, recorder, logsearch.DefaultFieldNames())
	router := newTestRouter(Dependencies{LogSearch: logs})

	now := time.Now().UTC()
	payload := map[string]any{
		"project_id": "d9428888-122b-4c91-b2c5-7e4f2e7f4c11",
		"index": "app-logs-2026",
		"from": now.Add(-10*time.Minute).Format(time.RFC3339),
		"to": now.Format(time.RFC3339),
		"request_id": "req-1",
		"commit_sha": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		"deployment_id": "deploy-1",
		"environment": "staging",
		"limit": 20,
	}
	body, _ := json.Marshal(payload)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/logs/search", strings.NewReader(string(body)))
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if searcher.index != "app-logs-2026" || recorder.called != 1 {
		t.Fatalf("search/evidence not called: index=%q evidence=%d", searcher.index, recorder.called)
	}
	for _, expected := range []string{"git_commit_sha.keyword","deployment_id.keyword","environment.keyword"} {
		if !strings.Contains(string(searcher.query), expected) { t.Fatalf("missing filter %q in %s", expected, searcher.query) }
	}
	if recorder.source["customer_email"] != "[REDACTED]" {
		t.Fatalf("raw sensitive field reached evidence recorder: %#v", recorder.source)
	}
	if strings.Contains(rec.Body.String(), "private@example.test") {
		t.Fatal("sensitive source data leaked in API response")
	}
	if !strings.Contains(rec.Body.String(), "evidence-123") {
		t.Fatal("response should identify persisted evidence")
	}
}

func TestLogSearchRejectsInvalidRequest(t *testing.T) {
	gin.SetMode(gin.TestMode)
	searcher := &fakeLogSearcher{}
	recorder := &fakeEvidenceRecorder{}
	router := newTestRouter(Dependencies{LogSearch: logsearch.NewService(searcher, recorder, logsearch.DefaultFieldNames())})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/logs/search", strings.NewReader(`{"project_id":"bad","index":"*","from":"yesterday","to":"today"}`))
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
	if recorder.called != 0 {
		t.Fatal("invalid request must not create evidence")
	}
}
