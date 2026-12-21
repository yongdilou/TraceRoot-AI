package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/evidencelifecycle"
)

type fakeEvidenceLifecycleRepository struct {
	transitionInput evidencelifecycle.TransitionInput
	eventsPage evidencelifecycle.Page
}

func (f *fakeEvidenceLifecycleRepository) Transition(_ context.Context, input evidencelifecycle.TransitionInput) (evidencelifecycle.Event, error) {
	f.transitionInput = input
	return evidencelifecycle.Event{
		EvidenceID: input.EvidenceID, SequenceNo: 1, EventType: "INVALIDATED",
		FromStatus: evidencelifecycle.StatusActive, ToStatus: input.ToStatus,
		Reason: input.Reason, ActorType: "ANONYMOUS",
		EventHash: strings.Repeat("a", 64),
	}, nil
}

func (f *fakeEvidenceLifecycleRepository) ListEvents(_ context.Context, _, _ string, after int64, _ int) (evidencelifecycle.Page, error) {
	f.eventsPage.After = after
	return f.eventsPage, nil
}

func TestEvidenceLifecycleRoutesTransitionAndReadTimeline(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repository := &fakeEvidenceLifecycleRepository{
		eventsPage: evidencelifecycle.Page{Items: []evidencelifecycle.Event{}, After: 4},
	}
	service := evidencelifecycle.NewService(repository)
	router := newTestRouter(Dependencies{EvidenceLifecycleService: service})
	projectID := "d9428888-122b-4c91-b2c5-7e4f2e7f4c11"
	evidenceID := "c3c38888-122b-4c91-b2c5-7e4f2e7f4c33"

	body := `{"status":"INVALIDATED","reason":"The record was associated with another request."}`
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPatch,
		"/api/v1/projects/"+projectID+"/evidence/"+evidenceID+"/lifecycle",
		strings.NewReader(body))
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	if repository.transitionInput.ToStatus != evidencelifecycle.StatusInvalidated {
		t.Fatalf("unexpected transition target: %q", repository.transitionInput.ToStatus)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet,
		"/api/v1/projects/"+projectID+"/evidence/"+evidenceID+"/lifecycle-events?after=4&limit=20", nil)
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("lifecycle timeline must not be cached")
	}
	if repository.eventsPage.After != 4 {
		t.Fatalf("expected cursor 4, got %d", repository.eventsPage.After)
	}
}

func TestEvidenceLifecycleRouteRejectsInvalidCursor(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := evidencelifecycle.NewService(&fakeEvidenceLifecycleRepository{})
	router := newTestRouter(Dependencies{EvidenceLifecycleService: service})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet,
		"/api/v1/projects/d9428888-122b-4c91-b2c5-7e4f2e7f4c11/evidence/c3c38888-122b-4c91-b2c5-7e4f2e7f4c33/lifecycle-events?after=-1", nil)
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
}
