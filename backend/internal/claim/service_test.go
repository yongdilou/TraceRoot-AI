package claim

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	claimdomain "github.com/yongdilou/TraceRoot-AI/backend/internal/domain/claim"
)

type memoryRepository struct {
	created CreateInput
	attached AttachEvidenceInput
	status claimdomain.EpistemicStatus
	conflict CreateConflictInput
	revisionClaimID string
	revision RevisionInput
	attachErr error
}

func (m *memoryRepository) Create(_ context.Context, input CreateInput) (Claim, error) {
	m.created = input
	return Claim{
		ID: "a1a18888-122b-4c91-b2c5-7e4f2e7f4c11", ProjectID: input.ProjectID,
		Key: input.Key, Type: input.Type, Statement: input.Statement,
		Scope: input.Scope, Conditions: input.Conditions,
		EpistemicStatus: claimdomain.EpistemicUnknown,
		ApprovalStatus: claimdomain.ApprovalDraft,
		ValidationStatus: claimdomain.ValidationNotTested,
	}, nil
}
func (m *memoryRepository) CreateRevision(_ context.Context, claimID string, input RevisionInput) (Claim, error) {
	m.revisionClaimID, m.revision = claimID, input
	return Claim{ID: "b2b28888-122b-4c91-b2c5-7e4f2e7f4c22", SupersedesClaimID: claimID, Revision: 2,
		Type: input.Type, Statement: input.Statement, EpistemicStatus: claimdomain.EpistemicUnknown,
		ApprovalStatus: claimdomain.ApprovalDraft, ValidationStatus: claimdomain.ValidationNotTested}, nil
}
func (m *memoryRepository) GetByID(context.Context, string) (Claim, error) { return Claim{}, nil }
func (m *memoryRepository) List(context.Context, string, int, int) ([]Claim, error) { return []Claim{}, nil }
func (m *memoryRepository) AttachEvidence(_ context.Context, _ string, input AttachEvidenceInput) (ClaimEvidence, error) {
	m.attached = input
	if m.attachErr != nil { return ClaimEvidence{}, m.attachErr }
	return ClaimEvidence{EvidenceID: input.EvidenceID, RelationType: input.RelationType}, nil
}
func (m *memoryRepository) SetEpistemicStatus(_ context.Context, _ string, next claimdomain.EpistemicStatus, _ string) (Claim, error) {
	m.status = next
	return Claim{EpistemicStatus: next, ApprovalStatus: claimdomain.ApprovalDraft, ValidationStatus: claimdomain.ValidationNotTested}, nil
}
func (m *memoryRepository) ListEvents(context.Context, string, int64, int) (EventPage, error) {
	return EventPage{Items: []Event{}}, nil
}
func (m *memoryRepository) CreateConflict(_ context.Context, input CreateConflictInput) (Conflict, error) {
	m.conflict = input
	return Conflict{ProjectID: input.ProjectID, Type: input.Type, Status: "OPEN"}, nil
}
func (m *memoryRepository) ListConflicts(context.Context, string, int, int) ([]Conflict, error) {
	return []Conflict{}, nil
}

func TestCreateClaimDefaultsToUnknownDraftAndNotTested(t *testing.T) {
	repository := &memoryRepository{}
	service := NewService(repository)
	item, err := service.Create(context.Background(), CreateInput{
		ProjectID: "d9428888-122b-4c91-b2c5-7e4f2e7f4c11",
		Key: " Invoice.Amount.As_Is ", Type: "as_is_behavior",
		Statement: "The invoice page renders the value persisted by the service.",
		Scope: json.RawMessage(`{"service":"invoice"}`),
		Conditions: json.RawMessage(`["staging"]`),
	})
	if err != nil { t.Fatal(err) }
	if item.Key != "invoice.amount.as_is" || item.Type != ClaimAsIsBehavior {
		t.Fatalf("claim key/type were not normalized: %#v", item)
	}
	if item.EpistemicStatus != claimdomain.EpistemicUnknown ||
		item.ApprovalStatus != claimdomain.ApprovalDraft ||
		item.ValidationStatus != claimdomain.ValidationNotTested {
		t.Fatalf("unexpected initial claim states: %#v", item)
	}
	if string(repository.created.Scope) != `{"service":"invoice"}` ||
		string(repository.created.Conditions) != `["staging"]` {
		t.Fatalf("scope/conditions were not preserved: %s / %s", repository.created.Scope, repository.created.Conditions)
	}
}

func TestCreateRejectsInvalidClaimShape(t *testing.T) {
	service := NewService(&memoryRepository{})
	base := CreateInput{
		ProjectID: "d9428888-122b-4c91-b2c5-7e4f2e7f4c11",
		Key: "valid.key", Type: ClaimBusinessRule,
		Statement: "A business rule statement with enough detail.",
	}
	cases := []CreateInput{
		func() CreateInput { v := base; v.Key = "Bad Key"; return v }(),
		func() CreateInput { v := base; v.Type = "MADE_UP"; return v }(),
		func() CreateInput { v := base; v.Scope = json.RawMessage(`[]`); return v }(),
		func() CreateInput { v := base; v.Conditions = json.RawMessage(`{}`); return v }(),
		func() CreateInput { v := base; v.ProjectID = "invalid"; return v }(),
	}
	for i, input := range cases {
		if _, err := service.Create(context.Background(), input); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("case %d: expected ErrInvalidInput, got %v", i, err)
		}
	}
}

func TestSetEpistemicStatusDoesNotExposeApprovalOrValidationMutation(t *testing.T) {
	repository := &memoryRepository{}
	service := NewService(repository)
	item, err := service.SetEpistemicStatus(context.Background(),
		"a1a18888-122b-4c91-b2c5-7e4f2e7f4c11", "inferred", "req-1")
	if err != nil { t.Fatal(err) }
	if repository.status != claimdomain.EpistemicInferred ||
		item.ApprovalStatus != claimdomain.ApprovalDraft ||
		item.ValidationStatus != claimdomain.ValidationNotTested {
		t.Fatalf("epistemic transition changed independent governance states: %#v", item)
	}
	_, err = service.SetEpistemicStatus(context.Background(),
		"a1a18888-122b-4c91-b2c5-7e4f2e7f4c11", "GUESSED", "req-2")
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("invalid epistemic status should be rejected, got %v", err)
	}
}

func TestAttachEvidenceAndConflictValidateTypedInputs(t *testing.T) {
	repository := &memoryRepository{}
	service := NewService(repository)
	_, err := service.AttachEvidence(context.Background(),
		"a1a18888-122b-4c91-b2c5-7e4f2e7f4c11",
		AttachEvidenceInput{
			EvidenceID: "c3c38888-122b-4c91-b2c5-7e4f2e7f4c33",
			RelationType: "supports",
		})
	if err != nil { t.Fatal(err) }
	if repository.attached.RelationType != RelationSupports {
		t.Fatalf("relation was not normalized: %q", repository.attached.RelationType)
	}

	_, err = service.CreateConflict(context.Background(), CreateConflictInput{
		ProjectID: "d9428888-122b-4c91-b2c5-7e4f2e7f4c11",
		LeftClaimID: "a1a18888-122b-4c91-b2c5-7e4f2e7f4c11",
		RightClaimID: "b2b28888-122b-4c91-b2c5-7e4f2e7f4c22",
		Type: "claim_contradiction",
		Description: "Observed and expected behavior are inconsistent.",
	})
	if err != nil { t.Fatal(err) }
	if repository.conflict.Type != "CLAIM_CONTRADICTION" {
		t.Fatalf("conflict type was not normalized: %s", repository.conflict.Type)
	}
	_, err = service.CreateConflict(context.Background(), CreateConflictInput{
		ProjectID: "d9428888-122b-4c91-b2c5-7e4f2e7f4c11",
		LeftClaimID: "a1a18888-122b-4c91-b2c5-7e4f2e7f4c11",
		RightClaimID: "a1a18888-122b-4c91-b2c5-7e4f2e7f4c11",
		Type: "CLAIM_CONTRADICTION",
		Description: "A claim cannot conflict with itself.",
	})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("self-conflict should be rejected, got %v", err)
	}
}

func TestInactiveEvidenceCannotBeLinkedToAClaim(t *testing.T) {
	repository := &memoryRepository{attachErr: ErrEvidenceInactive}
	service := NewService(repository)
	_, err := service.AttachEvidence(context.Background(),
		"a1a18888-122b-4c91-b2c5-7e4f2e7f4c11",
		AttachEvidenceInput{
			EvidenceID: "c3c38888-122b-4c91-b2c5-7e4f2e7f4c33",
			RelationType: RelationSupports,
		})
	if !errors.Is(err, ErrEvidenceInactive) {
		t.Fatalf("expected inactive evidence rejection, got %v", err)
	}
}

func TestEvidenceRequirementsForEpistemicStatus(t *testing.T) {
	cases := []struct {
		name string
		status claimdomain.EpistemicStatus
		supporting int
		contradicting int
		want error
	}{
		{name: "observed without support", status: claimdomain.EpistemicObserved, want: ErrInsufficientEvidence},
		{name: "observed with counter evidence", status: claimdomain.EpistemicObserved, supporting: 1, contradicting: 1, want: ErrConflictingEvidence},
		{name: "inferred with support only", status: claimdomain.EpistemicInferred, supporting: 1},
		{name: "evidence supported with no active support", status: claimdomain.EpistemicEvidenceSupported, contradicting: 1, want: ErrInsufficientEvidence},
		{name: "refuted with contradiction only", status: claimdomain.EpistemicRefuted, contradicting: 1},
		{name: "refuted with support and contradiction", status: claimdomain.EpistemicRefuted, supporting: 1, contradicting: 1, want: ErrConflictingEvidence},
		{name: "contested requires both directions", status: claimdomain.EpistemicContested, supporting: 1, want: ErrInsufficientEvidence},
		{name: "contested with both directions", status: claimdomain.EpistemicContested, supporting: 1, contradicting: 1},
		{name: "unknown remains available without evidence", status: claimdomain.EpistemicUnknown},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateEvidenceForEpistemicStatus(tc.status, tc.supporting, tc.contradicting)
			if err != tc.want { t.Fatalf("got %v, want %v", err, tc.want) }
		})
	}
}

func TestCreateRevisionNormalizesPartialChangesAndRequiresReason(t *testing.T) {
	repository := &memoryRepository{}
	service := NewService(repository)
	parentID := "a1a18888-122b-4c91-b2c5-7e4f2e7f4c11"
	item, err := service.CreateRevision(context.Background(), parentID, RevisionInput{
		Type: "business_rule",
		Statement: "The invoice total must equal the sum of active invoice lines.",
		Scope: json.RawMessage(`{"service":"invoice"}`),
		ChangeReason: "Corrected the statement after checking the persisted calculation path.",
	})
	if err != nil { t.Fatal(err) }
	if repository.revisionClaimID != parentID || repository.revision.Type != ClaimBusinessRule {
		t.Fatalf("revision input was not normalized or routed: %#v", repository)
	}
	if item.SupersedesClaimID != parentID || item.Revision != 2 ||
		item.EpistemicStatus != claimdomain.EpistemicUnknown ||
		item.ApprovalStatus != claimdomain.ApprovalDraft ||
		item.ValidationStatus != claimdomain.ValidationNotTested {
		t.Fatalf("new revision did not start in conservative states: %#v", item)
	}
}

func TestCreateRevisionRejectsEmptyOrInvalidRevision(t *testing.T) {
	service := NewService(&memoryRepository{})
	parentID := "a1a18888-122b-4c91-b2c5-7e4f2e7f4c11"
	_, err := service.CreateRevision(context.Background(), parentID, RevisionInput{
		ChangeReason: "Attempted no-op revision.",
	})
	if !errors.Is(err, ErrNoRevisionChanges) { t.Fatalf("expected empty revision rejection, got %v", err) }

	_, err = service.CreateRevision(context.Background(), parentID, RevisionInput{
		Statement: "short", ChangeReason: "Changed the statement with an invalid short value.",
	})
	if !errors.Is(err, ErrInvalidInput) { t.Fatalf("expected invalid statement rejection, got %v", err) }

	_, err = service.CreateRevision(context.Background(), parentID, RevisionInput{
		Statement: "A corrected claim statement of sufficient length.",
		ChangeReason: "   ",
	})
	if !errors.Is(err, ErrInvalidInput) { t.Fatalf("expected missing reason rejection, got %v", err) }
}
