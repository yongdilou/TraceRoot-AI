package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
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


func TestRequestIDRejectsUnsafeClientValues(t *testing.T) {
	invalid := []struct {
		name  string
		value string
	}{
		{name: "carriage return and line feed", value: "trace\r\nforged: value"},
		{name: "embedded newline", value: "trace" + string([]byte{10}) + "forged"},
		{name: "space", value: "trace with spaces"},
		{name: "tab", value: "trace\tvalue"},
		{name: "NUL", value: "trace" + string([]byte{0}) + "value"},
		{name: "non ASCII", value: "trace-é"},
		{name: "too long", value: strings.Repeat("a", 129)},
	}
	for _, tc := range invalid {
		t.Run(tc.name, func(t *testing.T) {
			r := NewRouter(Dependencies{})
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
			req.Header.Set("X-Request-ID", tc.value)
			r.ServeHTTP(rec, req)

			got := rec.Header().Get("X-Request-ID")
			if got == tc.value || !isValidRequestID(got) {
				t.Fatalf("unsafe request ID was not replaced: input=%q output=%q", tc.value, got)
			}
			if len(got) != 32 {
				t.Fatalf("expected a 128-bit hex request ID, got %q", got)
			}
		})
	}
}

func TestRequestIDAcceptsSafeCorrelationLabel(t *testing.T) {
	const expected = "trace:worker_2.1-request"
	r := NewRouter(Dependencies{})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	req.Header.Set("X-Request-ID", expected)
	r.ServeHTTP(rec, req)
	if got := rec.Header().Get("X-Request-ID"); got != expected {
		t.Fatalf("safe request ID changed: got %q want %q", got, expected)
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
