package goldensnapshot

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"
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
}

func (f *fakeRepository) Record(_ context.Context, input CreateInput) (Snapshot, error) {
	f.recordCalls++
	f.last = input
	return Snapshot{
		ID: "d4d48888-122b-4c91-b2c5-7e4f2e7f4d44",
		InvestigationID: input.InvestigationID,
		ProjectID: "d9428888-122b-4c91-b2c5-7e4f2e7f4c11",
		CaseID: input.CaseID,
		SchemaVersion: SnapshotSchemaVersion,
		ManifestVersion: input.ManifestVersion,
		ManifestSHA256: input.ManifestSHA256,
		EvaluatorVersion: input.EvaluatorVersion,
		InputSHA256: input.InputHash,
		SnapshotSHA256: input.SnapshotHash,
		EvaluationStatus: input.EvaluationStatus,
		InputSnapshot: input.InputSnapshot,
		EvaluationSnapshot: input.EvaluationSnapshot,
		AssessmentRevisions: input.AssessmentRevisions,
		EvidenceFingerprints: input.EvidenceFingerprints,
		ActorSubject: input.ActorSubject,
		RequestID: input.RequestID,
	}, nil
}
func (f *fakeRepository) ListLatest(context.Context, string, string, int) ([]Summary, error) {
	return f.listItems, nil
}
func (f *fakeRepository) GetByID(context.Context, string, string) (Snapshot, error) {
	return f.item, nil
}

func validCreateInput() CreateInput {
	manifest := json.RawMessage(`{"id":"invoice-amount-recalculation","schema_version":"traceroot.golden-case.v1"}`)
	manifestSum := sha256.Sum256(manifest)
	inputSnapshot := json.RawMessage(`{"manifest":` + string(manifest) + `, "report":{"case_id":"invoice-amount-recalculation"}}`)
	return CreateInput{
		InvestigationID: testInvestigationID,
		CaseID: "invoice-amount-recalculation",
		ManifestVersion: "traceroot.golden-case.v1",
		ManifestSHA256: hex.EncodeToString(manifestSum[:]),
		EvaluatorVersion: EvaluatorVersion,
		InputSnapshot: inputSnapshot,
		EvaluationSnapshot: json.RawMessage(`{"evaluation":{"status":"INCONCLUSIVE"}}`),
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
	tampered := first
	tampered.EvaluationSnapshot = json.RawMessage(`{"evaluation":{"status":"REJECTED"}}`)
	if VerifyIntegrity(tampered) != "BROKEN" {
		t.Fatal("tampered evaluation snapshot must fail integrity verification")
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
