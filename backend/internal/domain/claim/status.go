package claim

import "fmt"

type EpistemicStatus string
type ApprovalStatus string
type ValidationStatus string

const (
	EpistemicUnknown           EpistemicStatus = "UNKNOWN"
	EpistemicObserved          EpistemicStatus = "OBSERVED"
	EpistemicInferred          EpistemicStatus = "INFERRED"
	EpistemicEvidenceSupported EpistemicStatus = "EVIDENCE_SUPPORTED"
	EpistemicContested         EpistemicStatus = "CONTESTED"
	EpistemicRefuted           EpistemicStatus = "REFUTED"
	EpistemicSuperseded        EpistemicStatus = "SUPERSEDED"
)

const (
	ApprovalDraft          ApprovalStatus = "DRAFT"
	ApprovalReviewRequired ApprovalStatus = "REVIEW_REQUIRED"
	ApprovalApproved       ApprovalStatus = "APPROVED"
	ApprovalRejected       ApprovalStatus = "REJECTED"
	ApprovalRevoked        ApprovalStatus = "REVOKED"
	ApprovalExpired        ApprovalStatus = "EXPIRED"
)

const (
	ValidationNotTested      ValidationStatus = "NOT_TESTED"
	ValidationPass           ValidationStatus = "PASS"
	ValidationFail           ValidationStatus = "FAIL"
	ValidationStale          ValidationStatus = "STALE_VALIDATION"
	ValidationBlocked        ValidationStatus = "BLOCKED"
)

// State keeps epistemic confidence, human governance and implementation
// conformance separate. An approved rule can have stale implementation validation.
type State struct {
	Epistemic  EpistemicStatus
	Approval   ApprovalStatus
	Validation ValidationStatus
}

func (s State) Validate() error {
	if !validEpistemic(s.Epistemic) {
		return fmt.Errorf("invalid epistemic status %q", s.Epistemic)
	}
	if !validApproval(s.Approval) {
		return fmt.Errorf("invalid approval status %q", s.Approval)
	}
	if !validValidation(s.Validation) {
		return fmt.Errorf("invalid validation status %q", s.Validation)
	}
	return nil
}

func validEpistemic(v EpistemicStatus) bool {
	switch v {
	case EpistemicUnknown, EpistemicObserved, EpistemicInferred, EpistemicEvidenceSupported,
		EpistemicContested, EpistemicRefuted, EpistemicSuperseded:
		return true
	default:
		return false
	}
}

func validApproval(v ApprovalStatus) bool {
	switch v {
	case ApprovalDraft, ApprovalReviewRequired, ApprovalApproved, ApprovalRejected, ApprovalRevoked, ApprovalExpired:
		return true
	default:
		return false
	}
}

func validValidation(v ValidationStatus) bool {
	switch v {
	case ValidationNotTested, ValidationPass, ValidationFail, ValidationStale, ValidationBlocked:
		return true
	default:
		return false
	}
}
