package investigation

import "testing"

func TestInvestigationTransitions(t *testing.T) {
	allowed := [][2]Status{
		{Created, Triaging},
		{Triaging, Investigating},
		{Investigating, ConflictReview},
		{ConflictReview, Investigating},
		{Investigating, WaitingForReview},
		{WaitingForReview, Completed},
		{Blocked, Investigating},
	}
	for _, pair := range allowed {
		if err := ValidateTransition(pair[0], pair[1]); err != nil {
			t.Fatalf("expected allowed transition %s -> %s: %v", pair[0], pair[1], err)
		}
	}
}

func TestTerminalInvestigationCannotBeReopened(t *testing.T) {
	for _, terminal := range []Status{Completed, Inconclusive, Cancelled} {
		if ValidateTransition(terminal, Investigating) == nil {
			t.Fatalf("terminal state %s should not reopen", terminal)
		}
	}
}
