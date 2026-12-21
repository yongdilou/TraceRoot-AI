package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	claimapp "github.com/yongdilou/TraceRoot-AI/backend/internal/claim"
	claimdomain "github.com/yongdilou/TraceRoot-AI/backend/internal/domain/claim"
)

type fakeClaimRepository struct {
	created claimapp.CreateInput
	claimEvidence claimapp.AttachEvidenceInput
	epistemic claimdomain.EpistemicStatus
	conflict claimapp.CreateConflictInput
	revisionClaimID string
	revision claimapp.RevisionInput
	attachErr error
}

func (f *fakeClaimRepository) Create(_ context.Context, input claimapp.CreateInput) (claimapp.Claim, error) {
	f.created = input
	return claimapp.Claim{
		ID: "a1a18888-122b-4c91-b2c5-7e4f2e7f4c11", ProjectID: input.ProjectID,
		Key: input.Key, Type: input.Type, Statement: input.Statement,
		EpistemicStatus: claimdomain.EpistemicUnknown,
		ApprovalStatus: claimdomain.ApprovalDraft, ValidationStatus: claimdomain.ValidationNotTested,
	}, nil
}
func (f *fakeClaimRepository) CreateRevision(_ context.Context, claimID string, input claimapp.RevisionInput) (claimapp.Claim, error) {
	f.revisionClaimID, f.revision = claimID, input
	return claimapp.Claim{ID: "b2b28888-122b-4c91-b2c5-7e4f2e7f4c22", SupersedesClaimID: claimID, Revision: 2,
		Type: input.Type, Statement: input.Statement, EpistemicStatus: claimdomain.EpistemicUnknown,
		ApprovalStatus: claimdomain.ApprovalDraft, ValidationStatus: claimdomain.ValidationNotTested}, nil
}
func (f *fakeClaimRepository) GetByID(context.Context, string) (claimapp.Claim, error) {
	return claimapp.Claim{ID: "a1a18888-122b-4c91-b2c5-7e4f2e7f4c11"}, nil
}
func (f *fakeClaimRepository) List(context.Context, string, int, int) ([]claimapp.Claim, error) {
	return []claimapp.Claim{}, nil
}
func (f *fakeClaimRepository) AttachEvidence(_ context.Context, _ string, input claimapp.AttachEvidenceInput) (claimapp.ClaimEvidence, error) {
	f.claimEvidence = input
	if f.attachErr != nil { return claimapp.ClaimEvidence{}, f.attachErr }
	return claimapp.ClaimEvidence{EvidenceID: input.EvidenceID, RelationType: input.RelationType}, nil
}
func (f *fakeClaimRepository) SetEpistemicStatus(_ context.Context, _ string, next claimdomain.EpistemicStatus, _ string) (claimapp.Claim, error) {
	f.epistemic = next
	return claimapp.Claim{EpistemicStatus: next, ApprovalStatus: claimdomain.ApprovalDraft, ValidationStatus: claimdomain.ValidationNotTested}, nil
}
func (f *fakeClaimRepository) ListEvents(context.Context, string, int64, int) (claimapp.EventPage, error) {
	return claimapp.EventPage{Items: []claimapp.Event{}}, nil
}
func (f *fakeClaimRepository) CreateConflict(_ context.Context, input claimapp.CreateConflictInput) (claimapp.Conflict, error) {
	f.conflict = input
	return claimapp.Conflict{ID: "d4d48888-122b-4c91-b2c5-7e4f2e7f4d44", ProjectID: input.ProjectID, Type: input.Type, Status: "OPEN"}, nil
}
func (f *fakeClaimRepository) ListConflicts(context.Context, string, int, int) ([]claimapp.Conflict, error) {
	return []claimapp.Conflict{}, nil
}

func TestClaimAndConflictRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repository := &fakeClaimRepository{}
	router := newTestRouter(Dependencies{ClaimService: claimapp.NewService(repository)})
	projectID := "d9428888-122b-4c91-b2c5-7e4f2e7f4c11"
	claimID := "a1a18888-122b-4c91-b2c5-7e4f2e7f4c11"
	otherClaimID := "b2b28888-122b-4c91-b2c5-7e4f2e7f4c22"

	body := `{"claim_key":"invoice.amount.as_is","claim_type":"AS_IS_BEHAVIOR","statement":"The invoice page renders the value persisted by the service.","scope":{"service":"invoice"},"conditions":["staging"]}`
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/projects/"+projectID+"/claims", strings.NewReader(body))
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 claim, got %d: %s", rec.Code, rec.Body.String())
	}
	if string(repository.created.Scope) != `{"service":"invoice"}` {
		t.Fatalf("scope JSON was not received as raw JSON: %s", repository.created.Scope)
	}

	body = `{"claim_type":"BUSINESS_RULE","statement":"The invoice total equals the sum of active invoice lines.","change_reason":"Corrected after reviewing the current calculation path."}`
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/v1/claims/"+claimID+"/revisions", strings.NewReader(body))
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated || repository.revisionClaimID != claimID || repository.revision.Type != claimapp.ClaimBusinessRule {
		t.Fatalf("expected a new Claim revision, got %d: %s", rec.Code, rec.Body.String())
	}

	body = `{"evidence_id":"c3c38888-122b-4c91-b2c5-7e4f2e7f4c33","relation_type":"SUPPORTS","rationale":"Captured source agrees with this observed behavior."}`
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/v1/claims/"+claimID+"/evidence", strings.NewReader(body))
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 evidence relation, got %d: %s", rec.Code, rec.Body.String())
	}

	body = `{"epistemic_status":"INFERRED"}`
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPatch, "/api/v1/claims/"+claimID+"/epistemic-status", strings.NewReader(body))
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || repository.epistemic != claimdomain.EpistemicInferred {
		t.Fatalf("expected epistemic-only update, got %d: %s", rec.Code, rec.Body.String())
	}

	body = `{"conflict_type":"CLAIM_CONTRADICTION","left_claim_id":"`+claimID+`","right_claim_id":"`+otherClaimID+`","description":"Observed and expected behavior are inconsistent."}`
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/v1/projects/"+projectID+"/conflicts", strings.NewReader(body))
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 conflict, got %d: %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/projects/"+projectID+"/claims?limit=10&offset=5", nil)
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 list, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestClaimRoutesRejectInvalidPaginationAndUnknownStatus(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := newTestRouter(Dependencies{ClaimService: claimapp.NewService(&fakeClaimRepository{})})
	projectID := "d9428888-122b-4c91-b2c5-7e4f2e7f4c11"
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/"+projectID+"/claims?limit=101", nil)
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid page, got %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPatch, "/api/v1/claims/a1a18888-122b-4c91-b2c5-7e4f2e7f4c11/epistemic-status",
		strings.NewReader(`{"epistemic_status":"GUESSED"}`))
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid epistemic status, got %d", rec.Code)
	}
}

func TestClaimEvidenceEndpointRejectsInactiveSources(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repository := &fakeClaimRepository{attachErr: claimapp.ErrEvidenceInactive}
	router := newTestRouter(Dependencies{ClaimService: claimapp.NewService(repository)})
	claimID := "a1a18888-122b-4c91-b2c5-7e4f2e7f4c11"
	body := "{\"evidence_id\":\"c3c38888-122b-4c91-b2c5-7e4f2e7f4c33\",\"relation_type\":\"SUPPORTS\",\"rationale\":\"Evidence was stale before the link request.\"}"
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/claims/"+claimID+"/evidence", strings.NewReader(body))
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "CLAIM_EVIDENCE_INACTIVE") {
		t.Fatalf("expected inactive evidence conflict, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestClaimRevisionRouteRejectsNoOp(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := newTestRouter(Dependencies{ClaimService: claimapp.NewService(&fakeClaimRepository{})})
	claimID := "a1a18888-122b-4c91-b2c5-7e4f2e7f4c11"
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/claims/"+claimID+"/revisions",
		strings.NewReader(`{"change_reason":"This request does not change the claim."}`))
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "CLAIM_REVISION_EMPTY") {
		t.Fatalf("expected no-op revision rejection, got %d: %s", rec.Code, rec.Body.String())
	}
}
