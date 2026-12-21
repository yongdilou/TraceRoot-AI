package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/project"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/runtimetrace"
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


type routerRegistrationProjectRepository struct{}

func (routerRegistrationProjectRepository) Create(context.Context, project.CreateInput) (project.Project, error) {
	return project.Project{}, nil
}

func (routerRegistrationProjectRepository) List(context.Context, int, int) ([]project.Project, error) {
	return nil, nil
}

func (routerRegistrationProjectRepository) GetByID(context.Context, string) (project.Project, error) {
	return project.Project{}, project.ErrNotFound
}

func TestRouterRegistersProjectAndRuntimeRoutesWithConsistentWildcard(t *testing.T) {
	router := NewRouter(Dependencies{
		ProjectService: project.NewService(routerRegistrationProjectRepository{}),
		RuntimeTraces: runtimetrace.NewService(nil),
	})

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/projects/d9428888-122b-4c91-b2c5-7e4f2e7f4c11/runtime-spans?trace_id=0123456789abcdef0123456789abcdef",
		nil,
	)
	router.ServeHTTP(recorder, request)

	// The protected route must be registered and reach authentication middleware;
	// a 404 here would mean route registration/dispatch failed.
	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected protected runtime-span route to return 503 without auth configuration, got %d: %s", recorder.Code, recorder.Body.String())
	}
}
