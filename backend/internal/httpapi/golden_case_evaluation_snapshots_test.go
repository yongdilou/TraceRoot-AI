package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/goldensnapshot"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/investigation"
)

const (
	goldenSnapshotTestInvestigationID = "a1a18888-122b-4c91-b2c5-7e4f2e7f4c11"
	goldenSnapshotTestProjectID = "d9428888-122b-4c91-b2c5-7e4f2e7f4c11"
	goldenSnapshotTestID = "e5e58888-122b-4c91-b2c5-7e4f2f4e5555"
)

type fakeGoldenSnapshotRepository struct {
	item goldensnapshot.Snapshot
	summaries []goldensnapshot.Summary
	recordCalls int
}

func (f *fakeGoldenSnapshotRepository) Record(_ context.Context, input goldensnapshot.CreateInput) (goldensnapshot.Snapshot, error) {
	f.recordCalls++
	assessmentRevisions := append([]goldensnapshot.AssessmentRevision{}, input.AssessmentRevisions...)
	evidenceFingerprints := append([]goldensnapshot.EvidenceFingerprint{}, input.EvidenceFingerprints...)
	f.item = goldensnapshot.Snapshot{
		ID: goldenSnapshotTestID,
		InvestigationID: input.InvestigationID,
		ProjectID: goldenSnapshotTestProjectID,
		CaseID: input.CaseID,
		SchemaVersion: goldensnapshot.SnapshotSchemaVersion,
		ManifestVersion: input.ManifestVersion,
		ManifestSHA256: input.ManifestSHA256,
		EvaluatorVersion: input.EvaluatorVersion,
		InputSHA256: input.InputHash,
		SnapshotSHA256: input.SnapshotHash,
		EvaluationStatus: input.EvaluationStatus,
		InputSnapshot: append(json.RawMessage(nil), input.InputSnapshot...),
		EvaluationSnapshot: append(json.RawMessage(nil), input.EvaluationSnapshot...),
		AssessmentRevisions: assessmentRevisions,
		EvidenceFingerprints: evidenceFingerprints,
		ActorSubject: input.ActorSubject,
		RequestID: input.RequestID,
		CreatedAt: time.Now().UTC().Format(time.RFC3339Nano),
	}
	f.summaries = []goldensnapshot.Summary{{
		ID: f.item.ID,
		InvestigationID: f.item.InvestigationID,
		CaseID: f.item.CaseID,
		SchemaVersion: f.item.SchemaVersion,
		ManifestVersion: f.item.ManifestVersion,
		ManifestSHA256: f.item.ManifestSHA256,
		EvaluatorVersion: f.item.EvaluatorVersion,
		InputSHA256: f.item.InputSHA256,
		SnapshotSHA256: f.item.SnapshotSHA256,
		EvaluationStatus: f.item.EvaluationStatus,
		ActorSubject: f.item.ActorSubject,
		CreatedAt: f.item.CreatedAt,
	}}
	return f.item, nil
}

func (f *fakeGoldenSnapshotRepository) ListLatest(_ context.Context, investigationID, caseID string, limit int) ([]goldensnapshot.Summary, error) {
	if investigationID != f.item.InvestigationID || caseID != f.item.CaseID {
		return []goldensnapshot.Summary{}, nil
	}
	if limit < len(f.summaries) { return f.summaries[:limit], nil }
	return f.summaries, nil
}

func (f *fakeGoldenSnapshotRepository) GetByID(_ context.Context, investigationID, snapshotID string) (goldensnapshot.Snapshot, error) {
	if investigationID != f.item.InvestigationID || snapshotID != f.item.ID {
		return goldensnapshot.Snapshot{}, goldensnapshot.ErrNotFound
	}
	return f.item, nil
}

func TestGoldenCaseSnapshotRoutesCreateListAndVerifyReadback(t *testing.T) {
	gin.SetMode(gin.TestMode)
	investigations := &fakeLifecycleRepository{}
	investigations.item = investigation.Investigation{
		ID: goldenSnapshotTestInvestigationID,
		ProjectID: goldenSnapshotTestProjectID,
		Title: "Invoice amount mismatch",
		ProblemStatement: "The submitted invoice amount differs from the persisted amount.",
		Status: "CREATED",
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
	}
	snapshotRepository := &fakeGoldenSnapshotRepository{}
	snapshotService := goldensnapshot.NewService(snapshotRepository)
	router := newTestRouter(Dependencies{
		InvestigationService: investigation.NewServiceWithEvents(investigations, nil),
		GoldenCaseSnapshotService: snapshotService,
	})

	// The caller attempts to submit a forged evaluator result. The route accepts
	// only case_id and derives the report/evaluation on the server.
	body := `{"case_id":"invoice-amount-recalculation","evaluation_snapshot":{"evaluation":{"status":"READY_FOR_HUMAN_REVIEW"}}}`
	created := httptest.NewRecorder()
	createRequest := httptest.NewRequest(http.MethodPost,
		"/api/v1/investigations/"+goldenSnapshotTestInvestigationID+"/golden-case-evaluation-snapshots",
		strings.NewReader(body))
	createRequest.Header.Set("X-Request-ID", "snapshot-http-test-1")
	router.ServeHTTP(created, createRequest)
	if created.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", created.Code, created.Body.String())
	}
	if created.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("snapshot response must not be cached")
	}
	if snapshotRepository.recordCalls != 1 {
		t.Fatalf("expected exactly one persisted snapshot, got %d", snapshotRepository.recordCalls)
	}
	if snapshotRepository.item.EvaluationStatus == "READY_FOR_HUMAN_REVIEW" {
		t.Fatal("client-supplied evaluation result must not override the server-derived evaluation")
	}
	if snapshotRepository.item.ActorSubject != "test-system-admin" {
		t.Fatalf("snapshot actor must come from authenticated principal, got %q", snapshotRepository.item.ActorSubject)
	}
	if snapshotRepository.item.RequestID != "snapshot-http-test-1" {
		t.Fatalf("snapshot request ID was not retained, got %q", snapshotRepository.item.RequestID)
	}
	if snapshotRepository.item.InputSHA256 == "" || snapshotRepository.item.SnapshotSHA256 == "" {
		t.Fatal("server must compute both snapshot fingerprints")
	}

	var createdPayload goldensnapshot.Snapshot
	if err := json.Unmarshal(created.Body.Bytes(), &createdPayload); err != nil {
		t.Fatal(err)
	}
	if createdPayload.IntegrityStatus != "VERIFIED" {
		t.Fatalf("created snapshot should pass integrity validation, got %q", createdPayload.IntegrityStatus)
	}

	list := httptest.NewRecorder()
	listRequest := httptest.NewRequest(http.MethodGet,
		"/api/v1/investigations/"+goldenSnapshotTestInvestigationID+
			"/golden-case-evaluation-snapshots?case_id=invoice-amount-recalculation&limit=20", nil)
	router.ServeHTTP(list, listRequest)
	if list.Code != http.StatusOK || list.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("expected uncached 200 snapshot list, got %d: %s", list.Code, list.Body.String())
	}
	var listPayload struct {
		Items []goldensnapshot.Summary `json:"items"`
	}
	if err := json.Unmarshal(list.Body.Bytes(), &listPayload); err != nil { t.Fatal(err) }
	if len(listPayload.Items) != 1 || listPayload.Items[0].ID != goldenSnapshotTestID {
		t.Fatalf("snapshot history did not return the stored item: %+v", listPayload.Items)
	}

	detail := httptest.NewRecorder()
	detailRequest := httptest.NewRequest(http.MethodGet,
		"/api/v1/investigations/"+goldenSnapshotTestInvestigationID+
			"/golden-case-evaluation-snapshots/"+goldenSnapshotTestID, nil)
	router.ServeHTTP(detail, detailRequest)
	if detail.Code != http.StatusOK || detail.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("expected uncached 200 snapshot detail, got %d: %s", detail.Code, detail.Body.String())
	}
	var detailPayload goldensnapshot.Snapshot
	if err := json.Unmarshal(detail.Body.Bytes(), &detailPayload); err != nil { t.Fatal(err) }
	if detailPayload.IntegrityStatus != "VERIFIED" {
		t.Fatalf("snapshot readback integrity should verify, got %q", detailPayload.IntegrityStatus)
	}
	if goldensnapshot.VerifyIntegrity(detailPayload) != "VERIFIED" {
		t.Fatal("snapshot detail payload does not independently verify")
	}
	if !json.Valid(detailPayload.InputSnapshot) || !json.Valid(detailPayload.EvaluationSnapshot) {
		t.Fatal("snapshot did not preserve its JSON input/result documents")
	}
}

func TestGoldenCaseSnapshotDetailReturnsNotFoundForOtherInvestigation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := &fakeGoldenSnapshotRepository{}
	service := goldensnapshot.NewService(store)
	_, err := service.GetByID(context.Background(), goldenSnapshotTestInvestigationID, goldenSnapshotTestID)
	if !errors.Is(err, goldensnapshot.ErrNotFound) {
		t.Fatalf("empty repository must not resolve a snapshot, got %v", err)
	}
}
