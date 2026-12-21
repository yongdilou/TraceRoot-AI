package goldencase

import "time"

const ManifestSchemaVersion = "traceroot.golden-case.v1"

type EvaluationStatus string
type Conclusion string
type CheckStatus string

const (
	StatusReadyForHumanReview EvaluationStatus = "READY_FOR_HUMAN_REVIEW"
	StatusInconclusive         EvaluationStatus = "INCONCLUSIVE"
	StatusRejected             EvaluationStatus = "REJECTED"

	ConclusionEvidenceSupported Conclusion = "EVIDENCE_SUPPORTED"
	ConclusionInconclusive      Conclusion = "INCONCLUSIVE"
	ConclusionBlocked           Conclusion = "BLOCKED"

	CheckPass    CheckStatus = "PASS"
	CheckFail    CheckStatus = "FAIL"
	CheckUnknown CheckStatus = "UNKNOWN"
	CheckBlocked CheckStatus = "BLOCKED"
)

type Manifest struct {
	SchemaVersion           string                `json:"schema_version"`
	ID                      string                `json:"id"`
	Title                   string                `json:"title"`
	Description             string                `json:"description"`
	RequiresRuntimeIdentity bool                  `json:"requires_runtime_identity"`
	MinimumAlternatives     int                   `json:"minimum_alternatives"`
	RequiredChecks          []CheckRequirement    `json:"required_checks"`
	RequiredEvidence        []EvidenceRequirement `json:"required_evidence"`
}

type CheckRequirement struct {
	ID               string `json:"id"`
	Description      string `json:"description"`
	RequiresEvidence bool   `json:"requires_evidence"`
}

type EvidenceRequirement struct {
	Type                  string `json:"type"`
	MinimumCount          int    `json:"minimum_count"`
	RequiresSourceVersion bool   `json:"requires_source_version"`
}

type Report struct {
	CaseID                 string            `json:"case_id"`
	Conclusion             Conclusion        `json:"conclusion"`
	RuntimeIdentity        RuntimeIdentity   `json:"runtime_identity"`
	ObservabilityStatus    string            `json:"observability_status"`
	Checks                 []CheckResult     `json:"checks"`
	Evidence               []Evidence        `json:"evidence"`
	Claims                 []ClaimAssessment `json:"claims"`
	AlternativesConsidered []string          `json:"alternatives_considered"`
	OpenConflicts          []string          `json:"open_conflicts"`
	UnknownCodes           []string          `json:"unknown_codes"`
	InferenceFlags         []string          `json:"inference_flags"`
}

type RuntimeIdentity struct {
	Status             string   `json:"status"`
	CommitSHA          string   `json:"commit_sha,omitempty"`
	DeploymentID       string   `json:"deployment_id,omitempty"`
	Environment        string   `json:"environment,omitempty"`
	VerificationMethod string   `json:"verification_method,omitempty"`
	EvidenceIDs        []string `json:"evidence_ids"`
}

type CheckResult struct {
	ID          string      `json:"id"`
	Status      CheckStatus `json:"status"`
	EvidenceIDs []string    `json:"evidence_ids"`
	Note        string      `json:"note,omitempty"`
}

type Evidence struct {
	ID              string   `json:"id"`
	Type            string   `json:"type"`
	SourceLocator   string   `json:"source_locator"`
	SourceVersion   string   `json:"source_version,omitempty"`
	ContentHash     string   `json:"content_hash"`
	LifecycleStatus string   `json:"lifecycle_status"`
	TaintLabels     []string `json:"taint_labels"`
}

type ClaimAssessment struct {
	ID                string              `json:"id"`
	Statement         string              `json:"statement"`
	EpistemicStatus   string              `json:"epistemic_status"`
	ApprovalStatus    string              `json:"approval_status,omitempty"`
	ValidationStatus  string              `json:"validation_status,omitempty"`
	NegativeAssertion bool                `json:"negative_assertion"`
	CausalAssertion   bool                `json:"causal_assertion"`
	CausalBasis       string              `json:"causal_basis,omitempty"`
	EvidenceLinks     []ClaimEvidenceLink `json:"evidence_links"`
}

type ClaimEvidenceLink struct {
	EvidenceID string `json:"evidence_id"`
	Relation   string `json:"relation"`
	Rationale  string `json:"rationale"`
}

type Finding struct {
	Code     string `json:"code"`
	Severity string `json:"severity"`
	Message  string `json:"message"`
}

type Evaluation struct {
	SchemaVersion       string           `json:"schema_version"`
	CaseID              string           `json:"case_id"`
	Status              EvaluationStatus `json:"status"`
	ReadyForHumanReview bool             `json:"ready_for_human_review"`
	PassedChecks        int              `json:"passed_checks"`
	RequiredChecks      int              `json:"required_checks"`
	Findings            []Finding        `json:"findings"`
	GeneratedAt         time.Time        `json:"generated_at"`
	Interpretation      string           `json:"interpretation"`
}
