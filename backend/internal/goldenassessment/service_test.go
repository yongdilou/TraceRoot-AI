package goldenassessment

import (
	"context"
	"errors"
	"testing"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/goldencase"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/investigation"
)

const testInvestigationID = "a1a18888-122b-4c91-b2c5-7e4f2e7f4c11"

type fakeInvestigationRepository struct { item investigation.Investigation }

func (f *fakeInvestigationRepository) Create(context.Context, investigation.CreateInput, []byte, []byte) (investigation.Investigation, error) {
	return f.item, nil
}
func (f *fakeInvestigationRepository) GetByID(_ context.Context, id string) (investigation.Investigation, error) {
	if id != f.item.ID { return investigation.Investigation{}, investigation.ErrNotFound }
	return f.item, nil
}

type fakeAssessmentRepository struct {
	recordCalls int
	lastInput RecordInput
	items []Assessment
}
func (f *fakeAssessmentRepository) Record(_ context.Context, input RecordInput) (Assessment, error) {
	f.recordCalls++
	f.lastInput = input
	item := Assessment{
		ID: "c8c88888-122b-4c91-b2c5-7e4f2e7f4c88",
		InvestigationID: input.InvestigationID,
		ProjectID: "d9428888-122b-4c91-b2c5-7e4f2e7f4c11",
		CaseID: input.CaseID, CheckID: input.CheckID, RevisionNo: 1,
		Status: input.Status, Rationale: input.Rationale, ActorSubject: input.ActorSubject,
		Evidence: []EvidenceLink{},
	}
	f.items = append(f.items, item)
	return item, nil
}
func (f *fakeAssessmentRepository) ListLatest(context.Context, string, string) ([]Assessment, error) {
	return f.items, nil
}

func newTestService(t *testing.T, store *fakeAssessmentRepository) *Service {
	t.Helper()
	catalog, err := goldencase.LoadCatalog()
	if err != nil { t.Fatal(err) }
	investigations := investigation.NewService(&fakeInvestigationRepository{
		item: investigation.Investigation{
			ID: testInvestigationID,
			ProjectID: "d9428888-122b-4c91-b2c5-7e4f2e7f4c11",
		},
	})
	return NewService(store, investigations, catalog)
}

func TestRecordRequiresManifestCheckAndEvidenceForPass(t *testing.T) {
	store := &fakeAssessmentRepository{}
	service := newTestService(t, store)
	base := RecordInput{
		InvestigationID: testInvestigationID,
		CaseID: "invoice-amount-recalculation",
		CheckID: "currency_minor_units",
		Status: StatusPass,
		Rationale: "Currency scale and minor-unit conversion were independently checked.",
		ActorSubject: "issuer|reviewer-1",
	}
	if _, err := service.Record(context.Background(), base); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("PASS without evidence must be rejected, got %v", err)
	}
	if store.recordCalls != 0 { t.Fatal("invalid assessment must not reach repository") }

	base.CheckID = "invented_check"
	base.Evidence = []EvidenceLinkInput{{
		EvidenceID: "c3c38888-122b-4c91-b2c5-7e4f2e7f4c33",
		RelationType: RelationSupports,
		Rationale: "This pinned source snapshot supports the check assessment.",
	}}
	if _, err := service.Record(context.Background(), base); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown manifest check must be rejected, got %v", err)
	}
	if store.recordCalls != 0 { t.Fatal("unknown check must not reach repository") }
}

func TestRecordUsesAuthenticatedActorAndKeepsUnknownExplicit(t *testing.T) {
	store := &fakeAssessmentRepository{}
	service := newTestService(t, store)
	item, err := service.Record(context.Background(), RecordInput{
		InvestigationID: testInvestigationID,
		CaseID: "invoice-amount-recalculation",
		CheckID: "currency_minor_units",
		Status: StatusUnknown,
		Rationale: "The source snapshot needed to verify this check is not available.",
		ActorSubject: "issuer|reviewer-2",
	})
	if err != nil { t.Fatal(err) }
	if item.Status != StatusUnknown || item.ActorSubject != "issuer|reviewer-2" {
		t.Fatalf("status or authenticated actor was lost: %+v", item)
	}
	if store.recordCalls != 1 || store.lastInput.ActorSubject != "issuer|reviewer-2" {
		t.Fatalf("unexpected repository input: %+v", store.lastInput)
	}
}
