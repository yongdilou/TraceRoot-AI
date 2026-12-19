package investigation

import (
	"context"
	"testing"
)

const (
	testInvestigationID = "a1a18888-122b-4c91-b2c5-7e4f2e7f4c11"
	testHypothesisID    = "b2b28888-122b-4c91-b2c5-7e4f2e7f4c22"
	testEvidenceID      = "c3c38888-122b-4c91-b2c5-7e4f2e7f4c33"
)

type lifecycleMemoryRepository struct {
	memoryInvestigationRepository
	hypothesis Hypothesis
	assessment HypothesisEvidence
}

func (m *lifecycleMemoryRepository) CreateHypothesis(_ context.Context, investigationID string, input CreateHypothesisInput) (Hypothesis, error) {
	m.hypothesis = Hypothesis{
		ID: testHypothesisID, InvestigationID: investigationID, ProjectID: m.item.ProjectID,
		Statement: input.Statement, Status: HypothesisProposed,
		ExpectedIfTrue: input.ExpectedIfTrue, ExpectedIfFalse: input.ExpectedIfFalse,
		FalsificationConditions: input.FalsificationConditions,
		AlternativeExplanations: input.AlternativeExplanations,
	}
	return m.hypothesis, nil
}

func (m *lifecycleMemoryRepository) AttachHypothesisEvidence(_ context.Context, _, _ string, input AttachEvidenceInput) (HypothesisEvidence, error) {
	m.assessment = HypothesisEvidence{
		HypothesisID: testHypothesisID, EvidenceID: input.EvidenceID, RelationType: input.RelationType,
		Rationale: input.Rationale, AssessedByType: "ANONYMOUS", EvidenceType: "LOG",
		ContentHash: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		LifecycleStatus: "ACTIVE", TaintLabels: []string{"untrusted_runtime_log"},
	}
	return m.assessment, nil
}

func (m *lifecycleMemoryRepository) UpdateHypothesisStatus(_ context.Context, _, _ string, next HypothesisStatus, _ string) (Hypothesis, error) {
	if !CanTransitionHypothesisStatus(m.hypothesis.Status, next) {
		return Hypothesis{}, ErrInvalidTransition
	}
	m.hypothesis.Status = next
	return m.hypothesis, nil
}

func (m *lifecycleMemoryRepository) ListHypotheses(context.Context, string) ([]Hypothesis, error) {
	return []Hypothesis{m.hypothesis}, nil
}

func (m *lifecycleMemoryRepository) ListHypothesisEvidence(context.Context, string, string) ([]HypothesisEvidence, error) {
	return []HypothesisEvidence{m.assessment}, nil
}

func TestCreateHypothesisNormalizesAndBoundsInputs(t *testing.T) {
	repo := &lifecycleMemoryRepository{}
	repo.item.ProjectID = "d9428888-122b-4c91-b2c5-7e4f2e7f4c11"
	service := NewService(repo)

	got, err := service.CreateHypothesis(context.Background(), testInvestigationID, CreateHypothesisInput{
		Statement: "  Empty IDs cause the repository filter to be skipped. ",
		ExpectedIfTrue: "No ID predicate appears in the query.",
		FalsificationConditions: []string{"  Query contains an ID predicate. ", "Query contains an ID predicate."},
		AlternativeExplanations: []string{"A different code path performs the filter."},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != HypothesisProposed || got.Statement != "Empty IDs cause the repository filter to be skipped." {
		t.Fatalf("unexpected hypothesis: %#v", got)
	}
	if len(got.FalsificationConditions) != 1 {
		t.Fatalf("expected duplicate conditions to be removed: %#v", got.FalsificationConditions)
	}
}

func TestAttachEvidencePreservesTaintAndRequiresTypedRelation(t *testing.T) {
	service := NewService(&lifecycleMemoryRepository{})
	got, err := service.AttachHypothesisEvidence(context.Background(), testInvestigationID, testHypothesisID, AttachEvidenceInput{
		EvidenceID: testEvidenceID, RelationType: EvidenceContradicts,
		Rationale: "The source shows a predicate is retained.",
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.RelationType != EvidenceContradicts || len(got.TaintLabels) != 1 || got.TaintLabels[0] != "untrusted_runtime_log" {
		t.Fatalf("unexpected evidence assessment: %#v", got)
	}
	_, err = service.AttachHypothesisEvidence(context.Background(), testInvestigationID, testHypothesisID, AttachEvidenceInput{
		EvidenceID: testEvidenceID, RelationType: "MAKES_TRUE",
	})
	if err == nil {
		t.Fatal("expected invalid relation type to be rejected")
	}
}

func TestHypothesisTransitionsRequireReopenForNewEvidence(t *testing.T) {
	if !CanTransitionHypothesisStatus(HypothesisProposed, HypothesisInvestigating) {
		t.Fatal("PROPOSED -> INVESTIGATING should be allowed")
	}
	if !CanTransitionHypothesisStatus(HypothesisInvestigating, HypothesisRefuted) {
		t.Fatal("INVESTIGATING -> REFUTED should be allowed")
	}
	if CanTransitionHypothesisStatus(HypothesisProposed, HypothesisSupported) {
		t.Fatal("PROPOSED -> SUPPORTED must not skip investigation")
	}
	if !CanTransitionHypothesisStatus(HypothesisRefuted, HypothesisInvestigating) {
		t.Fatal("new evidence should allow an explicit reopen")
	}
	if CanTransitionHypothesisStatus(HypothesisSupported, HypothesisSupported) {
		t.Fatal("same-state transition should be rejected")
	}
}

func TestDecisiveHypothesisStatusesRequireUnconflictedActiveEvidence(t *testing.T) {
	cases := []struct {
		name string
		status HypothesisStatus
		supporting int
		contradicting int
		want error
	}{
		{name: "supported without support", status: HypothesisSupported, want: ErrInsufficientEvidence},
		{name: "supported with counter evidence", status: HypothesisSupported, supporting: 1, contradicting: 1, want: ErrConflictingEvidence},
		{name: "supported with support only", status: HypothesisSupported, supporting: 1},
		{name: "refuted without contradiction", status: HypothesisRefuted, want: ErrInsufficientEvidence},
		{name: "refuted with support evidence", status: HypothesisRefuted, supporting: 1, contradicting: 1, want: ErrConflictingEvidence},
		{name: "refuted with contradiction only", status: HypothesisRefuted, contradicting: 1},
		{name: "weakened without contradiction", status: HypothesisWeakened, want: ErrInsufficientEvidence},
		{name: "inconclusive does not require evidence", status: HypothesisInconclusive},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateHypothesisEvidenceForStatus(tc.status, tc.supporting, tc.contradicting)
			if err != tc.want {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
		})
	}
}
