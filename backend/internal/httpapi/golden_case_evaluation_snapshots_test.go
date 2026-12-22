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
	reevaluations []goldensnapshot.Reevaluation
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
		EvaluatorContractSHA256: input.EvaluatorContractSHA256,
		EvaluatorImplementationRevision: input.EvaluatorImplementationRevision,
		EvaluatorManifestCatalogSHA256: input.EvaluatorManifestCatalogSHA256,
		EvaluatorSourceRevision: input.EvaluatorSourceRevision,
		EvaluatorSourceDirty: input.EvaluatorSourceDirty,
		EvaluatorGoVersion: input.EvaluatorGoVersion,
		EvaluatorPlatform: input.EvaluatorPlatform,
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
		EvaluatorContractSHA256: f.item.EvaluatorContractSHA256,
		EvaluatorImplementationRevision: f.item.EvaluatorImplementationRevision,
		EvaluatorManifestCatalogSHA256: f.item.EvaluatorManifestCatalogSHA256,
		EvaluatorSourceRevision: f.item.EvaluatorSourceRevision,
		EvaluatorSourceDirty: f.item.EvaluatorSourceDirty,
		EvaluatorGoVersion: f.item.EvaluatorGoVersion,
		EvaluatorPlatform: f.item.EvaluatorPlatform,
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

func (f *fakeGoldenSnapshotRepository) RecordReevaluation(_ context.Context, input goldensnapshot.ReevaluationCreateInput) (goldensnapshot.Reevaluation, error) {
	item := goldensnapshot.Reevaluation{
		ID: "f6f68888-122b-4c91-b2c5-7e4f2f4f6f66",
		InvestigationID: input.InvestigationID,
		ProjectID: input.ProjectID,
		SnapshotID: input.SnapshotID,
		SourceSnapshotSHA256: input.SourceSnapshotSHA256,
		ManifestSHA256: input.ManifestSHA256,
		EvaluatorVersion: input.EvaluatorVersion,
		EvaluatorContractSHA256: input.EvaluatorContractSHA256,
		EvaluatorImplementationRevision: input.EvaluatorImplementationRevision,
		EvaluatorManifestCatalogSHA256: input.EvaluatorManifestCatalogSHA256,
		EvaluatorSourceRevision: input.EvaluatorSourceRevision,
		EvaluatorSourceDirty: input.EvaluatorSourceDirty,
		EvaluatorGoVersion: input.EvaluatorGoVersion,
		EvaluatorPlatform: input.EvaluatorPlatform,
		EvaluationStatus: input.EvaluationStatus,
		EvaluationResult: append(json.RawMessage(nil), input.EvaluationResult...),
		ResultSHA256: input.ResultSHA256,
		Reason: input.Reason,
		ActorSubject: input.ActorSubject,
		RequestID: input.RequestID,
		CreatedAt: time.Now().UTC().Format(time.RFC3339Nano),
	}
	f.reevaluations=append(f.reevaluations,item)
	return item,nil
}

func (f *fakeGoldenSnapshotRepository) ListReevaluations(_ context.Context, investigationID,snapshotID string, limit int) ([]goldensnapshot.Reevaluation,error) {
	items:=make([]goldensnapshot.Reevaluation,0)
	for _,item:=range f.reevaluations {
		if item.InvestigationID==investigationID&&item.SnapshotID==snapshotID { items=append(items,item) }
	}
	if len(items)>limit { items=items[:limit] }
	return items,nil
}

func TestGoldenCaseSnapshotReadSetFingerprintDetectsDrift(t *testing.T) {
	first := goldenCaseSnapshotDerivation{warnings: []string{"SAME_SOURCE_STATE"}}
	second := goldenCaseSnapshotDerivation{warnings: []string{"SAME_SOURCE_STATE"}}
	firstDigest, secondDigest, matched, err := verifyGoldenCaseSnapshotReadSets(first, second)
	if err != nil { t.Fatal(err) }
	if !matched || firstDigest == "" || firstDigest != secondDigest {
		t.Fatalf("identical read sets should produce matching digests: %q %q %v", firstDigest, secondDigest, matched)
	}

	second.warnings = []string{"SOURCE_CHANGED"}
	firstDigest, secondDigest, matched, err = verifyGoldenCaseSnapshotReadSets(first, second)
	if err != nil { t.Fatal(err) }
	if matched || firstDigest == secondDigest {
		t.Fatalf("changed read sets must not pass the double-collect check: %q %q %v", firstDigest, secondDigest, matched)
	}
}

type goldenSnapshotDriftRepository struct {
	*fakeLifecycleRepository
	reads int
}

func (r *goldenSnapshotDriftRepository) GetByID(ctx context.Context, id string) (investigation.Investigation, error) {
	item, err := r.fakeLifecycleRepository.GetByID(ctx, id)
	if err != nil { return investigation.Investigation{}, err }
	r.reads++
	if r.reads >= 2 {
		item.Title += " (changed during capture)"
		item.UpdatedAt = item.UpdatedAt.Add(time.Second)
	}
	return item, nil
}

func TestGoldenCaseSnapshotRouteRejectsSourceDriftWithoutPersistence(t *testing.T) {
	gin.SetMode(gin.TestMode)
	base := &fakeLifecycleRepository{}
	base.item = investigation.Investigation{
		ID: goldenSnapshotTestInvestigationID,
		ProjectID: goldenSnapshotTestProjectID,
		Title: "Invoice amount mismatch",
		ProblemStatement: "The submitted invoice amount differs from the persisted amount.",
		Status: "CREATED",
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
	}
	source := &goldenSnapshotDriftRepository{fakeLifecycleRepository: base}
	snapshotRepository := &fakeGoldenSnapshotRepository{}
	router := newTestRouter(Dependencies{
		InvestigationService: investigation.NewServiceWithEvents(source, nil),
		GoldenCaseSnapshotService: goldensnapshot.NewService(snapshotRepository),
	})
	request := httptest.NewRequest(http.MethodPost,
		"/api/v1/investigations/"+goldenSnapshotTestInvestigationID+"/golden-case-evaluation-snapshots",
		strings.NewReader(`{"case_id":"invoice-amount-recalculation"}`))
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusConflict {
		t.Fatalf("expected 409 when source changes between read passes, got %d: %s", response.Code, response.Body.String())
	}
	if !strings.Contains(response.Body.String(), "GOLDEN_CASE_SNAPSHOT_SOURCE_CHANGED_DURING_CAPTURE") {
		t.Fatalf("expected source-drift error code, got %s", response.Body.String())
	}
	if snapshotRepository.recordCalls != 0 {
		t.Fatalf("a drifted read set must not be persisted, Record called %d times", snapshotRepository.recordCalls)
	}
	if source.reads < 2 {
		t.Fatalf("expected two source reads, got %d", source.reads)
	}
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

	var captureMetadata struct {
		CaptureStartedAt time.Time `json:"capture_started_at"`
		CaptureCompletedAt time.Time `json:"capture_completed_at"`
		VerificationPassStartedAt time.Time `json:"verification_pass_started_at"`
		VerificationPassCompletedAt time.Time `json:"verification_pass_completed_at"`
		ConsistencyModel string `json:"consistency_model"`
		ConsistencyStatus string `json:"consistency_status"`
		ReadSetSHA256 string `json:"read_set_sha256"`
		VerificationReadSetSHA256 string `json:"verification_read_set_sha256"`
	}
	if err := json.Unmarshal(detailPayload.InputSnapshot, &captureMetadata); err != nil {
		t.Fatal(err)
	}
	if captureMetadata.CaptureStartedAt.IsZero() || captureMetadata.CaptureCompletedAt.Before(captureMetadata.CaptureStartedAt) ||
		captureMetadata.VerificationPassStartedAt.Before(captureMetadata.CaptureStartedAt) ||
		captureMetadata.VerificationPassCompletedAt.Before(captureMetadata.VerificationPassStartedAt) ||
		captureMetadata.CaptureCompletedAt.Before(captureMetadata.VerificationPassCompletedAt) ||
		captureMetadata.ConsistencyModel != goldensnapshot.SnapshotConsistencyModelDoubleCollect ||
		captureMetadata.ConsistencyStatus != goldensnapshot.SnapshotConsistencyStatusMatchedTwoPasses ||
		len(captureMetadata.ReadSetSHA256) != 64 ||
		captureMetadata.ReadSetSHA256 != captureMetadata.VerificationReadSetSHA256 {
		t.Fatalf("snapshot capture window/double-collect metadata is invalid: %+v", captureMetadata)
	}

	reason := `Recheck the captured report with the evaluator pinned to the historical snapshot.`
	replayed := httptest.NewRecorder()
	replayRequest := httptest.NewRequest(http.MethodPost,
		"/api/v1/investigations/"+goldenSnapshotTestInvestigationID+
			"/golden-case-evaluation-snapshots/"+goldenSnapshotTestID+"/reevaluations",
		strings.NewReader(`{"reason":`+mustJSONQuote(t,reason)+`, "evaluation_result":{"status":"READY_FOR_HUMAN_REVIEW"}}`))
	replayRequest.Header.Set("X-Request-ID","reevaluation-http-test-1")
	router.ServeHTTP(replayed,replayRequest)
	if replayed.Code!=http.StatusCreated {
		t.Fatalf("expected 201 for controlled re-evaluation, got %d: %s",replayed.Code,replayed.Body.String())
	}
	var reevaluation goldensnapshot.Reevaluation
	if err:=json.Unmarshal(replayed.Body.Bytes(),&reevaluation);err!=nil { t.Fatal(err) }
	if reevaluation.IntegrityStatus!="VERIFIED" || reevaluation.ActorSubject!="test-system-admin" ||
		reevaluation.RequestID!="reevaluation-http-test-1" || reevaluation.SnapshotID!=goldenSnapshotTestID {
		t.Fatalf("reevaluation must retain verified source linkage and authenticated attribution: %+v",reevaluation)
	}
	if reevaluation.EvaluationStatus!=snapshotRepository.item.EvaluationStatus {
		t.Fatalf("historical re-evaluation must derive its status from the captured report, got %q (source snapshot %q)",reevaluation.EvaluationStatus,snapshotRepository.item.EvaluationStatus)
	}
	if reevaluation.EvaluationStatus=="READY_FOR_HUMAN_REVIEW" {
		t.Fatal("the test's captured report is intentionally inconclusive; client result payload must be ignored")
	}
	reevaluations:=httptest.NewRecorder()
	treevaluationRequest:=httptest.NewRequest(http.MethodGet,
		"/api/v1/investigations/"+goldenSnapshotTestInvestigationID+
			"/golden-case-evaluation-snapshots/"+goldenSnapshotTestID+"/reevaluations?limit=20",nil)
	router.ServeHTTP(reevaluations,treevaluationRequest)
	if reevaluations.Code!=http.StatusOK || reevaluations.Header().Get("Cache-Control")!="no-store" {
		t.Fatalf("expected uncached 200 re-evaluation history, got %d: %s",reevaluations.Code,reevaluations.Body.String())
	}
	var history struct { Items []goldensnapshot.Reevaluation `json:"items"` }
	if err:=json.Unmarshal(reevaluations.Body.Bytes(),&history);err!=nil { t.Fatal(err) }
	if len(history.Items)!=1 || history.Items[0].IntegrityStatus!="VERIFIED" {
		t.Fatalf("re-evaluation history missing or failed integrity verification: %+v",history.Items)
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


func mustJSONQuote(t *testing.T,value string) string {
	t.Helper()
	encoded,err:=json.Marshal(value)
	if err!=nil { t.Fatal(err) }
	return string(encoded)
}
