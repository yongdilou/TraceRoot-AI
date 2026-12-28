package investigation

import "fmt"

type Status string

const (
	Created           Status = "CREATED"
	Triaging          Status = "TRIAGING"
	Investigating     Status = "INVESTIGATING"
	WaitingForEvidence Status = "WAITING_FOR_EVIDENCE"
	ConflictReview    Status = "CONFLICT_REVIEW"
	WaitingForReview  Status = "WAITING_FOR_REVIEW"
	Completed         Status = "COMPLETED"
	Inconclusive      Status = "INCONCLUSIVE"
	Blocked           Status = "BLOCKED"
	Cancelled         Status = "CANCELLED"
)

var transitions = map[Status]map[Status]bool{
	Created: {Triaging: true, Cancelled: true},
	Triaging: {Investigating: true, WaitingForEvidence: true, Blocked: true, Cancelled: true},
	Investigating: {WaitingForEvidence: true, ConflictReview: true, WaitingForReview: true, Completed: true, Inconclusive: true, Blocked: true, Cancelled: true},
	WaitingForEvidence: {Investigating: true, Blocked: true, Cancelled: true},
	ConflictReview: {Investigating: true, WaitingForReview: true, Inconclusive: true, Blocked: true, Cancelled: true},
	WaitingForReview: {Investigating: true, Completed: true, Inconclusive: true, Blocked: true},
	Blocked: {Triaging: true, Investigating: true, Cancelled: true},
}

func CanTransition(from, to Status) bool {
	return transitions[from][to]
}

func ValidateTransition(from, to Status) error {
	if !CanTransition(from, to) {
		return fmt.Errorf("invalid investigation transition: %s -> %s", from, to)
	}
	return nil
}
