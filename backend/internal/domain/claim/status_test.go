package claim

import "testing"

func TestIndependentClaimStates(t *testing.T) {
	// Code changes can stale implementation validation without revoking
	// the business owner's approval of the policy itself.
	state := State{
		Epistemic: EpistemicEvidenceSupported,
		Approval: ApprovalApproved,
		Validation: ValidationStale,
	}
	if err := state.Validate(); err != nil {
		t.Fatalf("valid independent state combination rejected: %v", err)
	}
}

func TestUnknownIsAValidEpistemicState(t *testing.T) {
	state := State{Epistemic: EpistemicUnknown, Approval: ApprovalDraft, Validation: ValidationNotTested}
	if err := state.Validate(); err != nil {
		t.Fatalf("UNKNOWN must be valid: %v", err)
	}
}

func TestInvalidStateIsRejected(t *testing.T) {
	state := State{Epistemic: "GUESSED", Approval: ApprovalDraft, Validation: ValidationNotTested}
	if err := state.Validate(); err == nil {
		t.Fatal("expected invalid epistemic status to fail")
	}
}
