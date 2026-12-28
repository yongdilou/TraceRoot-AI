package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHealthAndCapabilities(t *testing.T) {
	r := NewRouter(Dependencies{})
	for _, path := range []string{"/healthz", "/api/v1/capabilities"} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: expected 200, got %d", path, rec.Code)
		}
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/capabilities", nil)
	r.ServeHTTP(rec, req)
	var payload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	planned, ok := payload["planned"].([]any)
	if !ok || len(planned) == 0 {
		t.Fatal("planned capabilities must be explicit")
	}
}

func TestRequestIDIsReturned(t *testing.T) {
	r := NewRouter(Dependencies{})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	req.Header.Set("X-Request-ID", "test-request-1")
	r.ServeHTTP(rec, req)
	if got := rec.Header().Get("X-Request-ID"); got != "test-request-1" {
		t.Fatalf("unexpected request ID: %q", got)
	}
}
