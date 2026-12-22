package goldensnapshot

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/goldencase"
)

const (
	testInvestigationID = "a1a18888-122b-4c91-b2c5-7e4f2e7f4c11"
	testAssessmentID = "b2b28888-122b-4c91-b2c5-7e4f2e7f4c22"
	testEvidenceID = "c3c38888-122b-4c91-b2c5-7e4f2e7f4c33"
)

type fakeRepository struct {
	last CreateInput
	recordCalls int
	listItems []Summary
	item Snapshot
	reevaluations []Reevaluation
	registeredContracts []goldencase.EvaluatorContract
}

func (f *fakeRepository) Record(_ context.Context, input CreateInput) (Snapshot, error) {
	f.recordCalls++
	f.last = input
	item := Snapshot{
		ID: "d4d48888-122b-4c91-b2c5-7e4f2e7f4d44",
		InvestigationID: input.InvestigationID,
		ProjectID: "d9428888-122b-4c91-b2c5-7e4f2e7f4c11",
		CaseID: input.CaseID,
		SchemaVersion: SnapshotSchemaVersion,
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
		InputSnapshot: input.InputSnapshot,
		EvaluationSnapshot: input.EvaluationSnapshot,
		AssessmentRevisions: input.AssessmentRevisions,
		EvidenceFingerprints: input.EvidenceFingerprints,
		ActorSubject: input.ActorSubject,
		RequestID: input.RequestID,
	}
	f.item = item
	return item, nil
}
func (f *fakeRepository) RegisterEvaluatorContract(_ context.Context, contract goldencase.EvaluatorContract) error {
	f.registeredContracts = append(f.registeredContracts, contract)
	return nil
}

func (f *fakeRepository) ListLatest(context.Context, string, string, int) ([]Summary, error) {
	return f.listItems, nil
}
func (f *fakeRepository) GetByID(context.Context, string, string) (Snapshot, error) {
	return f.item, nil
}


func (f *fakeRepository) RecordReevaluation(_ context.Context, input ReevaluationCreateInput) (Reevaluation, error) {
	item := Reevaluation{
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
		CreatedAt: "2026-12-22T00:00:00Z",
	}
	f.reevaluations = append(f.reevaluations, item)
	return item, nil
}

func (f *fakeRepository) ListReevaluations(_ context.Context, investigationID, snapshotID string, limit int) ([]Reevaluation, error) {
	items := make([]Reevaluation, 0)
	for _, item := range f.reevaluations {
		if item.InvestigationID == investigationID && item.SnapshotID == snapshotID {
			items = append(items, item)
		}
	}
	if len(items) > limit { items = items[:limit] }
	return items, nil
}

func validCreateInput() CreateInput {
	manifest := json.RawMessage(`{"id":"invoice-amount-recalculation","schema_version":"traceroot.golden-case.v1"}`)
	manifestSum := sha256.Sum256(manifest)
	inputSnapshot := json.RawMessage(`{"schema_version":"traceroot.golden-case-evaluation-input.v2","capture_started_at":"2026-12-22T00:00:00Z","capture_completed_at":"2026-12-22T00:00:01Z","consistency_model":"SEQUENTIAL_READS_NOT_GLOBAL_REPEATABLE_READ","manifest":` + string(manifest) + `, "report":{"case_id":"invoice-amount-recalculation"}}`)
	return CreateInput{
		InvestigationID: testInvestigationID,
		CaseID: "invoice-amount-recalculation",
		ManifestVersion: "traceroot.golden-case.v1",
		ManifestSHA256: hex.EncodeToString(manifestSum[:]),
		EvaluatorVersion: EvaluatorVersion,
		InputSnapshot: inputSnapshot,
		EvaluationSnapshot: json.RawMessage(`{"schema_version":"traceroot.golden-case-preview.v1","case":{"id":"invoice-amount-recalculation","schema_version":"traceroot.golden-case.v1"},"evaluation":{"schema_version":"traceroot.golden-case-evaluation.v1","case_id":"invoice-amount-recalculation","status":"INCONCLUSIVE"}}`),
		AssessmentRevisions: []AssessmentRevision{{
			AssessmentID: testAssessmentID,
			CaseID: "invoice-amount-recalculation",
			CheckID: "currency_minor_units",
			RevisionNo: 3,
			Status: "UNKNOWN",
		}},
		EvidenceFingerprints: []EvidenceFingerprint{{
			EvidenceID: testEvidenceID,
			EvidenceType: "GIT_BLOB",
			ContentHash: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
			LifecycleStatus: "ACTIVE",
			TaintLabels: []string{"untrusted_repository_source"},
		}},
		ActorSubject: "https://issuer.example|reviewer-1",
		RequestID: "snapshot-request-1",
	}
}

func TestCreateComputesStableInputAndSnapshotHashes(t *testing.T) {
	store := &fakeRepository{}
	service := NewService(store)
	input := validCreateInput()

	first, err := service.Create(context.Background(), input)
	if err != nil { t.Fatal(err) }
	second, err := service.Create(context.Background(), input)
	if err != nil { t.Fatal(err) }

	if len(first.InputSHA256) != 64 || len(first.SnapshotSHA256) != 64 {
		t.Fatalf("expected SHA-256 fingerprints, got input=%q snapshot=%q", first.InputSHA256, first.SnapshotSHA256)
	}
	if first.IntegrityStatus != "VERIFIED" {
		t.Fatalf("new snapshot must verify against its persisted material, got %q", first.IntegrityStatus)
	}
	if first.EvaluatorContractSHA256 == "" || len(first.EvaluatorContractSHA256) != 64 ||
		first.EvaluatorImplementationRevision == "" || first.EvaluatorManifestCatalogSHA256 == "" ||
		first.EvaluatorGoVersion == "" || first.EvaluatorPlatform == "" {
		t.Fatalf("new snapshots must carry evaluator contract and build metadata: %+v", first)
	}
	tampered := first
	tampered.EvaluationSnapshot = json.RawMessage(`{"evaluation":{"status":"REJECTED"}}`)
	if VerifyIntegrity(tampered) != "BROKEN" {
		t.Fatal("tampered evaluation snapshot must fail integrity verification")
	}
	tamperedIdentity := first
	tamperedIdentity.EvaluatorContractSHA256 = strings.Repeat("f", 64)
	if VerifyIntegrity(tamperedIdentity) != "BROKEN" {
		t.Fatal("tampered evaluator contract identity must fail snapshot integrity verification")
	}
	if first.InputSHA256 != second.InputSHA256 || first.SnapshotSHA256 != second.SnapshotSHA256 {
		t.Fatalf("same versioned input must produce stable hashes: first=%+v second=%+v", first, second)
	}
	if store.last.InputHash != first.InputSHA256 || store.last.SnapshotHash != first.SnapshotSHA256 {
		t.Fatal("computed hashes were not passed to the persistence layer")
	}
	if len(store.last.AssessmentRevisions) != 1 || store.last.AssessmentRevisions[0].RevisionNo != 3 {
		t.Fatalf("assessment revision reference was not preserved: %+v", store.last.AssessmentRevisions)
	}
	if len(store.last.EvidenceFingerprints) != 1 || store.last.EvidenceFingerprints[0].ContentHash == "" {
		t.Fatalf("evidence fingerprint was not preserved: %+v", store.last.EvidenceFingerprints)
	}
}

func TestCreateSortsReferencesBeforeComputingSnapshotHash(t *testing.T) {
	inputA := validCreateInput()
	inputB := validCreateInput()
	inputA.EvidenceFingerprints = append(inputA.EvidenceFingerprints, EvidenceFingerprint{
		EvidenceID: "e5e58888-122b-4c91-b2c5-7e4f2e7f4e55",
		EvidenceType: "LOG_RECORD",
		ContentHash: "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc",
		LifecycleStatus: "ACTIVE",
	})
	inputB.EvidenceFingerprints = []EvidenceFingerprint{inputA.EvidenceFingerprints[1], inputA.EvidenceFingerprints[0]}
	firstStore, secondStore := &fakeRepository{}, &fakeRepository{}
	first, err := NewService(firstStore).Create(context.Background(), inputA)
	if err != nil { t.Fatal(err) }
	second, err := NewService(secondStore).Create(context.Background(), inputB)
	if err != nil { t.Fatal(err) }
	if first.SnapshotSHA256 != second.SnapshotSHA256 {
		t.Fatalf("reference ordering must not change the snapshot hash: %s != %s", first.SnapshotSHA256, second.SnapshotSHA256)
	}
}

func TestCreateRejectsMalformedOrUnboundedSnapshots(t *testing.T) {
	tests := []struct{
		name string
		mutate func(*CreateInput)
	}{
		{"invalid investigation ID", func(v *CreateInput) { v.InvestigationID = "not-a-uuid" }},
		{"invalid manifest digest", func(v *CreateInput) { v.ManifestSHA256 = "short" }},
		{"unrecognized evaluator version", func(v *CreateInput) { v.EvaluatorVersion = "latest" }},
		{"array instead of object", func(v *CreateInput) { v.InputSnapshot = json.RawMessage(`[]`) }},
		{"malformed evaluation JSON", func(v *CreateInput) { v.EvaluationSnapshot = json.RawMessage(`{"evaluation":`) }},
		{"oversized payload", func(v *CreateInput) { v.InputSnapshot = json.RawMessage(`{"body":"` + strings.Repeat("x", maxSnapshotBytes) + `"}`) }},
		{"assessment from another case", func(v *CreateInput) { v.AssessmentRevisions[0].CaseID = "logistics-bulk-owner-update" }},
		{"invalid evidence hash", func(v *CreateInput) { v.EvidenceFingerprints[0].ContentHash = "not-a-hash" }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &fakeRepository{}
			input := validCreateInput()
			tt.mutate(&input)
			_, err := NewService(store).Create(context.Background(), input)
			if err != ErrInvalidInput { t.Fatalf("expected ErrInvalidInput, got %v", err) }
			if store.recordCalls != 0 { t.Fatal("invalid snapshot must not reach persistence") }
		})
	}
}

func TestCreatePreservesEmptyReferenceCollectionsAsArrays(t *testing.T) {
	store := &fakeRepository{}
	input := validCreateInput()
	input.AssessmentRevisions = nil
	input.EvidenceFingerprints = nil

	item, err := NewService(store).Create(context.Background(), input)
	if err != nil { t.Fatal(err) }
	if item.IntegrityStatus != "VERIFIED" {
		t.Fatalf("empty reference collections must remain hash-stable, got %q", item.IntegrityStatus)
	}
	if store.last.AssessmentRevisions == nil || store.last.EvidenceFingerprints == nil {
		t.Fatal("empty reference collections must be persisted as empty arrays, not JSON null")
	}
	encoded, err := json.Marshal(struct {
		Assessments []AssessmentRevision `json:"assessment_revisions"`
		Evidence []EvidenceFingerprint `json:"evidence_fingerprints"`
	}{store.last.AssessmentRevisions, store.last.EvidenceFingerprints})
	if err != nil { t.Fatal(err) }
	if !strings.Contains(string(encoded), `"assessment_revisions":[]`) ||
		!strings.Contains(string(encoded), `"evidence_fingerprints":[]`) {
		t.Fatalf("expected canonical empty JSON arrays, got %s", encoded)
	}
}

func validReevaluableCreateInput(t *testing.T, caseID string) CreateInput {
	t.Helper()
	manifest := goldencase.Manifest{
		SchemaVersion: goldencase.ManifestSchemaVersion,
		ID: caseID,
		Title: "Archived evaluator fixture",
		Description: "A minimal manifest retained in the immutable source snapshot.",
		RequiredChecks: []goldencase.CheckRequirement{{
			ID: "currency_minor_units",
			Description: "Confirm the stored amount uses the expected minor-unit scale.",
			RequiresEvidence: false,
		}},
		RequiredEvidence: []goldencase.EvidenceRequirement{},
	}
	manifestJSON, err := json.Marshal(manifest)
	if err != nil { t.Fatal(err) }
	manifestSum := sha256.Sum256(manifestJSON)
	report := goldencase.Report{
		CaseID: caseID,
		Conclusion: goldencase.ConclusionInconclusive,
		RuntimeIdentity: goldencase.RuntimeIdentity{Status:"UNRESOLVED", EvidenceIDs:[]string{}},
		ObservabilityStatus: "UNKNOWN",
		Checks: []goldencase.CheckResult{{ID:"currency_minor_units",Status:goldencase.CheckUnknown,EvidenceIDs:[]string{}}},
		Evidence: []goldencase.Evidence{},
		Claims: []goldencase.ClaimAssessment{},
		AlternativesConsidered: []string{},
		OpenConflicts: []string{},
		UnknownCodes: []string{"VERSION_UNRESOLVED","OBSERVABILITY_INSUFFICIENT"},
		InferenceFlags: []string{},
	}
	reportJSON, err := json.Marshal(report)
	if err != nil { t.Fatal(err) }
	captureStartedAt := time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)
	verificationPassStartedAt := captureStartedAt.Add(500 * time.Millisecond)
	verificationPassCompletedAt := captureStartedAt.Add(1 * time.Second)
	captureCompletedAt := captureStartedAt.Add(1500 * time.Millisecond)
	readSetDigest := strings.Repeat("a", 64)
	inputJSON, err := json.Marshal(struct {
		SchemaVersion string `json:"schema_version"`
		CaptureStartedAt time.Time `json:"capture_started_at"`
		CaptureCompletedAt time.Time `json:"capture_completed_at"`
		VerificationPassStartedAt time.Time `json:"verification_pass_started_at"`
		VerificationPassCompletedAt time.Time `json:"verification_pass_completed_at"`
		ConsistencyModel string `json:"consistency_model"`
		ConsistencyStatus string `json:"consistency_status"`
		ReadSetSHA256 string `json:"read_set_sha256"`
		VerificationReadSetSHA256 string `json:"verification_read_set_sha256"`
		Manifest json.RawMessage `json:"manifest"`
		Report json.RawMessage `json:"report"`
	}{
		SnapshotInputSchemaVersion,captureStartedAt,captureCompletedAt,
		verificationPassStartedAt,verificationPassCompletedAt,
		SnapshotConsistencyModelDoubleCollect,SnapshotConsistencyStatusMatchedTwoPasses,
		readSetDigest,readSetDigest,manifestJSON,reportJSON,
	})
	if err != nil { t.Fatal(err) }
	return CreateInput{
		InvestigationID:testInvestigationID,
		CaseID:caseID,
		ManifestVersion:goldencase.ManifestSchemaVersion,
		ManifestSHA256:hex.EncodeToString(manifestSum[:]),
		EvaluatorVersion:EvaluatorVersion,
		InputSnapshot:inputJSON,
		EvaluationSnapshot:json.RawMessage(`{"schema_version":"traceroot.golden-case-preview.v1","case":{"id":"` + caseID + `","schema_version":"traceroot.golden-case.v1"},"evaluation":{"schema_version":"traceroot.golden-case-evaluation.v1","case_id":"` + caseID + `","status":"INCONCLUSIVE"}}`),
		AssessmentRevisions:[]AssessmentRevision{},
		EvidenceFingerprints:[]EvidenceFingerprint{},
		ActorSubject:"https://issuer.example|reviewer-1",
		RequestID:"snapshot-request-reevaluate",
	}
}

func TestReevaluateUsesCapturedManifestAndReportAndAppendsHistory(t *testing.T) {
	store := &fakeRepository{}
	service := NewService(store)
	input := validReevaluableCreateInput(t,"archived-case-01")
	snapshot, err := service.Create(context.Background(),input)
	if err != nil { t.Fatal(err) }
	originalInput := append(json.RawMessage(nil),snapshot.InputSnapshot...)
	originalHash := snapshot.SnapshotSHA256

	result, err := service.Reevaluate(context.Background(),ReevaluateInput{
		InvestigationID:testInvestigationID,
		SnapshotID:snapshot.ID,
		Reason:"Compare the archived report under the pinned evaluator version.",
		ActorSubject:"https://issuer.example|reviewer-2",
		RequestID:"reevaluate-request-1",
	})
	if err != nil { t.Fatal(err) }
	if result.IntegrityStatus!="VERIFIED" || result.EvaluationStatus!="INCONCLUSIVE" {
		t.Fatalf("unexpected reevaluation result: %+v",result)
	}
	if result.SourceSnapshotSHA256!=originalHash || result.ManifestSHA256!=snapshot.ManifestSHA256 {
		t.Fatalf("reevaluation lost its source linkage: %+v",result)
	}
	if result.EvaluatorVersion!=EvaluatorVersion || result.ActorSubject!="https://issuer.example|reviewer-2" {
		t.Fatalf("reevaluation version/actor attribution mismatch: %+v",result)
	}
	if string(store.item.InputSnapshot)!=string(originalInput) || store.item.SnapshotSHA256!=originalHash {
		t.Fatal("reevaluation must never modify the original snapshot")
	}
	items,err:=service.ListReevaluations(context.Background(),testInvestigationID,snapshot.ID,20)
	if err!=nil { t.Fatal(err) }
	if len(items)!=1 || items[0].IntegrityStatus!="VERIFIED" {
		t.Fatalf("reevaluation history was not returned with integrity metadata: %+v",items)
	}
	tamperedResult:=items[0]
	tamperedResult.EvaluationResult=json.RawMessage(`{"status":"READY_FOR_HUMAN_REVIEW"}`)
	if VerifyReevaluationIntegrity(tamperedResult)!="BROKEN" {
		t.Fatal("mutating a stored re-evaluation result must break its result hash")
	}
	tamperedProject:=items[0]
	tamperedProject.ProjectID="f7f78888-122b-4c91-b2c5-7e4f2f4f7f77"
	if VerifyReevaluationIntegrity(tamperedProject)!="BROKEN" {
		t.Fatal("mutating the project scope must break the re-evaluation result hash")
	}

	// Even a self-consistent result hash cannot make a record belong to a
	// different source snapshot: the reader binds it back to the selected source.
	foreignSource:=store.reevaluations[0]
	foreignSource.SourceSnapshotSHA256=strings.Repeat("e",64)
	material,err:=json.Marshal(reevaluationHashMaterial{
		InvestigationID:foreignSource.InvestigationID,
		ProjectID:foreignSource.ProjectID,
		SnapshotID:foreignSource.SnapshotID,
		SourceSnapshotSHA256:foreignSource.SourceSnapshotSHA256,
		ManifestSHA256:foreignSource.ManifestSHA256,
		EvaluatorVersion:foreignSource.EvaluatorVersion,
		EvaluationStatus:foreignSource.EvaluationStatus,
		EvaluationResult:foreignSource.EvaluationResult,
		Reason:foreignSource.Reason,
		ActorSubject:foreignSource.ActorSubject,
		RequestID:foreignSource.RequestID,
	})
	if err!=nil { t.Fatal(err) }
	foreignSum:=sha256.Sum256(material)
	foreignSource.ResultSHA256=hex.EncodeToString(foreignSum[:])
	store.reevaluations[0]=foreignSource
	items,err=service.ListReevaluations(context.Background(),testInvestigationID,snapshot.ID,20)
	if err!=nil { t.Fatal(err) }
	if len(items)!=1 || items[0].IntegrityStatus!="BROKEN" {
		t.Fatalf("re-evaluation history must remain bound to the exact selected source snapshot: %+v",items)
	}
}

func TestReevaluateRejectsBrokenSnapshotAndUnsupportedInput(t *testing.T) {
	t.Run("broken source digest",func(t *testing.T){
		store:=&fakeRepository{}
		service:=NewService(store)
		snapshot,err:=service.Create(context.Background(),validReevaluableCreateInput(t,"archived-case-02"))
		if err!=nil { t.Fatal(err) }
		store.item.InputSnapshot=append(store.item.InputSnapshot,[]byte(" ")...)
		_,err=service.Reevaluate(context.Background(),ReevaluateInput{
			InvestigationID:testInvestigationID,SnapshotID:snapshot.ID,
			Reason:"Verify the integrity failure is fail-closed.",ActorSubject:"reviewer",
		})
		if err!=ErrSnapshotIntegrity { t.Fatalf("expected ErrSnapshotIntegrity, got %v",err) }
	})
	t.Run("malformed historical schema",func(t *testing.T){
		store:=&fakeRepository{}
		service:=NewService(store)
		input:=validReevaluableCreateInput(t,"archived-case-03")
		var captured map[string]json.RawMessage
		if err:=json.Unmarshal(input.InputSnapshot,&captured);err!=nil { t.Fatal(err) }
		captured["schema_version"]=json.RawMessage(`"unknown"`)
		encodedInput,err:=json.Marshal(captured)
		if err!=nil { t.Fatal(err) }
		input.InputSnapshot=json.RawMessage(encodedInput)
		snapshot,err:=service.Create(context.Background(),input)
		if err!=nil { t.Fatal(err) }
		_,err=service.Reevaluate(context.Background(),ReevaluateInput{
			InvestigationID:testInvestigationID,SnapshotID:snapshot.ID,
			Reason:"Reject a snapshot input with an unsupported schema.",ActorSubject:"reviewer",
		})
		if err!=ErrSnapshotInputInvalid { t.Fatalf("expected ErrSnapshotInputInvalid, got %v",err) }
	})
}

func TestReevaluateRejectsMissingReasonAndInvalidActor(t *testing.T) {
	store:=&fakeRepository{}
	service:=NewService(store)
	snapshot,err:=service.Create(context.Background(),validReevaluableCreateInput(t,"archived-case-04"))
	if err!=nil { t.Fatal(err) }
	_,err=service.Reevaluate(context.Background(),ReevaluateInput{
		InvestigationID:testInvestigationID,SnapshotID:snapshot.ID,
		Reason:"short",ActorSubject:"reviewer",
	})
	if err!=ErrInvalidInput { t.Fatalf("expected invalid short reason, got %v",err) }

	_,err=service.Reevaluate(context.Background(),ReevaluateInput{
		InvestigationID:testInvestigationID,SnapshotID:snapshot.ID,
		Reason:"A valid reason for this test, but actor contains a forbidden newline.",ActorSubject:"reviewer\nforged",
	})
	if err!=ErrInvalidInput { t.Fatalf("expected invalid actor subject, got %v",err) }
}

func TestReevaluateSeparatesSnapshotIntegrityFromEvaluatorAvailability(t *testing.T) {
	store:=&fakeRepository{}
	service:=NewService(store)
	snapshot,err:=service.Create(context.Background(),validReevaluableCreateInput(t,"archived-case-05"))
	if err!=nil { t.Fatal(err) }

	store.item.EvaluatorVersion="traceroot.golden-case-evaluator.v0"
	material,err:=json.Marshal(snapshotHashMaterial{
		SchemaVersion:store.item.SchemaVersion,
		InvestigationID:store.item.InvestigationID,
		CaseID:store.item.CaseID,
		ManifestVersion:store.item.ManifestVersion,
		ManifestSHA256:store.item.ManifestSHA256,
		EvaluatorVersion:store.item.EvaluatorVersion,
		EvaluatorContractSHA256:store.item.EvaluatorContractSHA256,
		EvaluatorImplementationRevision:store.item.EvaluatorImplementationRevision,
		EvaluatorManifestCatalogSHA256:store.item.EvaluatorManifestCatalogSHA256,
		EvaluatorSourceRevision:store.item.EvaluatorSourceRevision,
		EvaluatorSourceDirty:store.item.EvaluatorSourceDirty,
		EvaluatorGoVersion:store.item.EvaluatorGoVersion,
		EvaluatorPlatform:store.item.EvaluatorPlatform,
		EvaluationStatus:store.item.EvaluationStatus,
		InputSHA256:store.item.InputSHA256,
		EvaluationSnapshot:store.item.EvaluationSnapshot,
		AssessmentRevisions:store.item.AssessmentRevisions,
		EvidenceFingerprints:store.item.EvidenceFingerprints,
		ActorSubject:store.item.ActorSubject,
		RequestID:store.item.RequestID,
	})
	if err!=nil { t.Fatal(err) }
	sum:=sha256.Sum256(material)
	store.item.SnapshotSHA256=hex.EncodeToString(sum[:])
	if VerifyIntegrity(store.item)!="VERIFIED" {
		t.Fatal("a hash-consistent snapshot should remain integrity-verified even when its evaluator is unavailable")
	}
	_,err=service.Reevaluate(context.Background(),ReevaluateInput{
		InvestigationID:testInvestigationID,SnapshotID:snapshot.ID,
		Reason:"Request re-evaluation using the unavailable historical evaluator.",ActorSubject:"reviewer",
	})
	if err!=ErrEvaluatorUnavailable { t.Fatalf("expected ErrEvaluatorUnavailable, got %v",err) }
}

func TestReevaluateAcceptsLegacySequentialReadSnapshotV2(t *testing.T) {
	store := &fakeRepository{}
	service := NewService(store)
	input := validReevaluableCreateInput(t, "archived-case-v2-compat")
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(input.InputSnapshot, &fields); err != nil { t.Fatal(err) }
	fields["schema_version"] = json.RawMessage(`"traceroot.golden-case-evaluation-input.v2"`)
	fields["consistency_model"] = json.RawMessage(`"SEQUENTIAL_READS_NOT_GLOBAL_REPEATABLE_READ"`)
	delete(fields, "verification_pass_started_at")
	delete(fields, "verification_pass_completed_at")
	delete(fields, "consistency_status")
	delete(fields, "read_set_sha256")
	delete(fields, "verification_read_set_sha256")
	encoded, err := json.Marshal(fields)
	if err != nil { t.Fatal(err) }
	input.InputSnapshot = json.RawMessage(encoded)
	snapshot, err := service.Create(context.Background(), input)
	if err != nil { t.Fatal(err) }
	result, err := service.Reevaluate(context.Background(), ReevaluateInput{
		InvestigationID: testInvestigationID,
		SnapshotID: snapshot.ID,
		Reason: "Confirm backwards-compatible re-evaluation of a v2 sequential snapshot.",
		ActorSubject: "reviewer",
	})
	if err != nil { t.Fatalf("legacy v2 snapshot should remain re-evaluable: %v", err) }
	if result.IntegrityStatus != "VERIFIED" || result.EvaluationStatus != "INCONCLUSIVE" {
		t.Fatalf("unexpected v2 re-evaluation result: %+v", result)
	}
}

func rehashSnapshotForTest(item Snapshot) Snapshot {
	material, err := json.Marshal(snapshotHashMaterial{
		SchemaVersion: item.SchemaVersion,
		InvestigationID: item.InvestigationID,
		CaseID: item.CaseID,
		ManifestVersion: item.ManifestVersion,
		ManifestSHA256: item.ManifestSHA256,
		EvaluatorVersion: item.EvaluatorVersion,
		EvaluatorContractSHA256: item.EvaluatorContractSHA256,
		EvaluatorImplementationRevision: item.EvaluatorImplementationRevision,
		EvaluatorManifestCatalogSHA256: item.EvaluatorManifestCatalogSHA256,
		EvaluatorSourceRevision: item.EvaluatorSourceRevision,
		EvaluatorSourceDirty: item.EvaluatorSourceDirty,
		EvaluatorGoVersion: item.EvaluatorGoVersion,
		EvaluatorPlatform: item.EvaluatorPlatform,
		EvaluationStatus: item.EvaluationStatus,
		InputSHA256: item.InputSHA256,
		EvaluationSnapshot: item.EvaluationSnapshot,
		AssessmentRevisions: item.AssessmentRevisions,
		EvidenceFingerprints: item.EvidenceFingerprints,
		ActorSubject: item.ActorSubject,
		RequestID: item.RequestID,
	})
	if err != nil { panic(err) }
	sum := sha256.Sum256(material)
	item.SnapshotSHA256 = hex.EncodeToString(sum[:])
	return item
}

func TestRegisterEvaluatorContractAndRejectUnpinnedHistoricalSnapshots(t *testing.T) {
	store := &fakeRepository{}
	service := NewService(store)
	if err := service.RegisterEvaluatorContract(context.Background()); err != nil {
		t.Fatalf("register evaluator contract: %v", err)
	}
	identity, err := service.EvaluatorIdentity()
	if err != nil { t.Fatal(err) }
	if len(store.registeredContracts) != 1 ||
		store.registeredContracts[0].SHA256 != identity.Contract.SHA256 {
		t.Fatalf("service did not register the exact active evaluator contract: %+v", store.registeredContracts)
	}

	snapshot, err := service.Create(context.Background(), validReevaluableCreateInput(t, "legacy-unpinned-case"))
	if err != nil { t.Fatal(err) }
	legacy := snapshot
	legacy.EvaluatorContractSHA256 = ""
	legacy.EvaluatorImplementationRevision = ""
	legacy.EvaluatorManifestCatalogSHA256 = ""
	legacy.EvaluatorSourceRevision = ""
	legacy.EvaluatorSourceDirty = ""
	legacy.EvaluatorGoVersion = ""
	legacy.EvaluatorPlatform = ""
	legacy = rehashSnapshotForTest(legacy)
	store.item = legacy
	if VerifyIntegrity(legacy) != "VERIFIED" {
		t.Fatal("legacy snapshots without a contract digest must remain readable and integrity-verifiable")
	}
	_, err = service.Reevaluate(context.Background(), ReevaluateInput{
		InvestigationID: testInvestigationID,
		SnapshotID: snapshot.ID,
		Reason: "Attempt to replay a legacy snapshot without a pinned evaluator contract.",
		ActorSubject: "reviewer",
	})
	if err != ErrEvaluatorIdentityUnavailable {
		t.Fatalf("legacy unpinned snapshot must fail closed, got %v", err)
	}
}

func TestReevaluateRejectsDifferentEvaluatorContract(t *testing.T) {
	store := &fakeRepository{}
	service := NewService(store)
	snapshot, err := service.Create(context.Background(), validReevaluableCreateInput(t, "contract-mismatch-case"))
	if err != nil { t.Fatal(err) }

	changed := snapshot
	changed.EvaluatorContractSHA256 = strings.Repeat("f", 64)
	changed = rehashSnapshotForTest(changed)
	store.item = changed
	if VerifyIntegrity(changed) != "VERIFIED" {
		t.Fatal("a self-consistent snapshot with another contract digest should remain internally valid")
	}
	_, err = service.Reevaluate(context.Background(), ReevaluateInput{
		InvestigationID: testInvestigationID,
		SnapshotID: snapshot.ID,
		Reason: "Refuse replay under a different evaluator semantic contract.",
		ActorSubject: "reviewer",
	})
	if err != ErrEvaluatorUnavailable {
		t.Fatalf("expected evaluator contract mismatch to be rejected, got %v", err)
	}
}

func TestReevaluateRejectsInvalidCaptureWindowMetadata(t *testing.T) {
	cases := []struct {
		name string
		mutate func(map[string]json.RawMessage)
	}{
		{
			name: "invalid start timestamp",
			mutate: func(fields map[string]json.RawMessage) { fields["capture_started_at"] = json.RawMessage(`"not-a-timestamp"`) },
		},
		{
			name: "completion before start",
			mutate: func(fields map[string]json.RawMessage) { fields["capture_completed_at"] = json.RawMessage(`"2026-12-21T23:59:59Z"`) },
		},
		{
			name: "incorrect consistency declaration",
			mutate: func(fields map[string]json.RawMessage) { fields["consistency_model"] = json.RawMessage(`"GLOBAL_REPEATABLE_READ"`) },
		},
		{
			name: "verification pass ends before it starts",
			mutate: func(fields map[string]json.RawMessage) { fields["verification_pass_completed_at"] = json.RawMessage(`"2026-12-21T23:59:59Z"`) },
		},
		{
			name: "read-set fingerprints do not match",
			mutate: func(fields map[string]json.RawMessage) { fields["verification_read_set_sha256"] = json.RawMessage(`"` + strings.Repeat("b", 64) + `"`) },
		},
	}
	for _, tc := range cases {
		t.Run(tc.name,func(t *testing.T){
			store:=&fakeRepository{}
			service:=NewService(store)
			input:=validReevaluableCreateInput(t,"archived-case-capture-window")
			var fields map[string]json.RawMessage
			if err:=json.Unmarshal(input.InputSnapshot,&fields);err!=nil { t.Fatal(err) }
			tc.mutate(fields)
			encoded,err:=json.Marshal(fields)
			if err!=nil { t.Fatal(err) }
			input.InputSnapshot=json.RawMessage(encoded)
			snapshot,err:=service.Create(context.Background(),input)
			if err!=nil { t.Fatalf("integrity-valid source bytes should remain recordable: %v",err) }
			_,err=service.Reevaluate(context.Background(),ReevaluateInput{
				InvestigationID:testInvestigationID,SnapshotID:snapshot.ID,
				Reason:"Reject a historical input with invalid capture-window metadata.",
				ActorSubject:"reviewer",
			})
			if err!=ErrSnapshotInputInvalid { t.Fatalf("expected ErrSnapshotInputInvalid, got %v",err) }
		})
	}
}
