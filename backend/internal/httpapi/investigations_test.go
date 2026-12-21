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
	"github.com/yongdilou/TraceRoot-AI/backend/internal/investigationevent"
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
	router := newTestRouter(Dependencies{InvestigationService: service})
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
	router := newTestRouter(Dependencies{InvestigationService: investigation.NewService(repo)})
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


type fakeInvestigationEventRepository struct {
	page investigationevent.Page
	after int64
	limit int
}

func (f *fakeInvestigationEventRepository) List(_ context.Context, _ string, after int64, limit int) (investigationevent.Page, error) {
	f.after = after
	f.limit = limit
	return f.page, nil
}

func TestInvestigationEventTimelineRoute(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := &fakeInvestigationRepository{}
	events := &fakeInvestigationEventRepository{
		page: investigationevent.Page{Items: []investigationevent.Event{{
			InvestigationID: "a1a18888-122b-4c91-b2c5-7e4f2e7f4c11",
			SequenceNo: 3, EventType: investigationevent.EventStatusChanged,
			ActorType: investigationevent.ActorSystem, EventHash: strings.Repeat("a", 64),
		}}, After: 2, NextAfter: 3},
	}
	service := investigation.NewServiceWithEvents(repo, events)
	router := newTestRouter(Dependencies{InvestigationService: service})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet,
		"/api/v1/investigations/a1a18888-122b-4c91-b2c5-7e4f2e7f4c11/events?after=2&limit=25", nil)
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if events.after != 2 || events.limit != 25 {
		t.Fatalf("unexpected repository pagination: after=%d limit=%d", events.after, events.limit)
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("event timeline must not be cached")
	}
	if !strings.Contains(rec.Body.String(), "STATUS_CHANGED") {
		t.Fatal("timeline response should include event type")
	}
}

func TestInvestigationEventTimelineRejectsInvalidCursor(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := investigation.NewServiceWithEvents(&fakeInvestigationRepository{}, &fakeInvestigationEventRepository{})
	router := newTestRouter(Dependencies{InvestigationService: service})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet,
		"/api/v1/investigations/a1a18888-122b-4c91-b2c5-7e4f2e7f4c11/events?after=-1", nil)
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestInvestigationEventTimelineUnavailableWithoutStore(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := investigation.NewService(&fakeInvestigationRepository{})
	router := newTestRouter(Dependencies{InvestigationService: service})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet,
		"/api/v1/investigations/a1a18888-122b-4c91-b2c5-7e4f2e7f4c11/events", nil)
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d: %s", rec.Code, rec.Body.String())
	}
}
