package evidencelifecycle

import (
	"context"
	"errors"
	"testing"
)

type memoryRepository struct {
	transitionInput TransitionInput
	page Page
}

func (m *memoryRepository) Transition(_ context.Context, input TransitionInput) (Event, error) {
	m.transitionInput = input
	return Event{
		EvidenceID: input.EvidenceID,
		SequenceNo: 1,
		EventType: "INVALIDATED",
		FromStatus: StatusActive,
		ToStatus: input.ToStatus,
		Reason: input.Reason,
		ActorType: "ANONYMOUS",
		EventHash: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
	}, nil
}

func (m *memoryRepository) ListEvents(_ context.Context, _, _ string, after int64, limit int) (Page, error) {
	m.page.After = after
	m.page.Items = make([]Event, 0, limit)
	return m.page, nil
}

func TestTransitionNormalizesTargetAndReason(t *testing.T) {
	repository := &memoryRepository{}
	service := NewService(repository)
	_, err := service.Transition(context.Background(), TransitionInput{
		ProjectID: "d9428888-122b-4c91-b2c5-7e4f2e7f4c11",
		EvidenceID: "c3c38888-122b-4c91-b2c5-7e4f2e7f4c33",
		ToStatus: " invalidated ",
		Reason: "  The record was associated with another request.  ",
	})
	if err != nil {
		t.Fatal(err)
	}
	if repository.transitionInput.ToStatus != StatusInvalidated {
		t.Fatalf("status was not normalized: %q", repository.transitionInput.ToStatus)
	}
	if repository.transitionInput.Reason != "The record was associated with another request." {
		t.Fatalf("reason was not normalized: %q", repository.transitionInput.Reason)
	}
}

func TestTransitionRejectsUnsafeTargetsAndMissingReasons(t *testing.T) {
	service := NewService(&memoryRepository{})
	base := TransitionInput{
		ProjectID: "d9428888-122b-4c91-b2c5-7e4f2e7f4c11",
		EvidenceID: "c3c38888-122b-4c91-b2c5-7e4f2e7f4c33",
		Reason: "A sufficiently detailed reason.",
	}
	for _, target := range []Status{StatusActive, "REANCHORED", "UNKNOWN"} {
		input := base
		input.ToStatus = target
		if _, err := service.Transition(context.Background(), input); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("target %q: expected ErrInvalidInput, got %v", target, err)
		}
	}
	base.ToStatus = StatusInvalidated
	base.Reason = "short"
	if _, err := service.Transition(context.Background(), base); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected short reason rejection, got %v", err)
	}
}

func TestListEventsValidatesCursorAndBounds(t *testing.T) {
	repository := &memoryRepository{page: Page{Items: []Event{}}}
	service := NewService(repository)
	projectID := "d9428888-122b-4c91-b2c5-7e4f2e7f4c11"
	evidenceID := "c3c38888-122b-4c91-b2c5-7e4f2e7f4c33"
	if _, err := service.ListEvents(context.Background(), projectID, evidenceID, -1, 20); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected negative cursor rejection, got %v", err)
	}
	if _, err := service.ListEvents(context.Background(), projectID, evidenceID, 0, 101); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected oversized page rejection, got %v", err)
	}
	if _, err := service.ListEvents(context.Background(), projectID, evidenceID, 7, 25); err != nil {
		t.Fatal(err)
	}
	if repository.page.After != 7 {
		t.Fatalf("cursor was not forwarded: %d", repository.page.After)
	}
}
