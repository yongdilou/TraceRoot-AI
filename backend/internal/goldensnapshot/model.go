package goldensnapshot

import (
	"encoding/json"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/goldencase"
)

const (
	SnapshotSchemaVersion = "traceroot.golden-case-evaluation-snapshot.v1"
	EvaluatorVersion      = goldencase.EvaluatorVersion
)

type AssessmentRevision struct {
	AssessmentID string `json:"assessment_id"`
	CaseID       string `json:"case_id"`
	CheckID      string `json:"check_id"`
	RevisionNo   int    `json:"revision_no"`
	Status       string `json:"status"`
}

type EvidenceFingerprint struct {
	EvidenceID      string   `json:"evidence_id"`
	EvidenceType    string   `json:"evidence_type"`
	ContentHash     string   `json:"content_hash"`
	SourceVersion   string   `json:"source_version,omitempty"`
	LifecycleStatus string   `json:"lifecycle_status"`
	TaintLabels     []string `json:"taint_labels"`
}

type CreateInput struct {
	InputHash            string
	SnapshotHash         string
	InvestigationID      string
	CaseID               string
	ManifestVersion      string
	ManifestSHA256       string
	EvaluatorVersion                 string
	EvaluatorContractSHA256         string
	EvaluatorImplementationRevision string
	EvaluatorManifestCatalogSHA256 string
	EvaluatorSourceRevision         string
	EvaluatorSourceDirty             string
	EvaluatorGoVersion               string
	EvaluatorPlatform                string
	InputSnapshot        json.RawMessage
	EvaluationSnapshot   json.RawMessage
	EvaluationStatus     string
	AssessmentRevisions  []AssessmentRevision
	EvidenceFingerprints []EvidenceFingerprint
	ActorSubject         string
	RequestID            string
}

type Snapshot struct {
	ID                   string                `json:"id"`
	InvestigationID      string                `json:"investigation_id"`
	ProjectID            string                `json:"project_id"`
	CaseID               string                `json:"case_id"`
	SchemaVersion        string                `json:"schema_version"`
	ManifestVersion      string                `json:"manifest_version"`
	ManifestSHA256       string                `json:"manifest_sha256"`
	EvaluatorVersion                 string                `json:"evaluator_version"`
	EvaluatorContractSHA256         string                `json:"evaluator_contract_sha256,omitempty"`
	EvaluatorImplementationRevision string                `json:"evaluator_implementation_revision,omitempty"`
	EvaluatorManifestCatalogSHA256 string                `json:"evaluator_manifest_catalog_sha256,omitempty"`
	EvaluatorSourceRevision         string                `json:"evaluator_source_revision,omitempty"`
	EvaluatorSourceDirty             string                `json:"evaluator_source_dirty,omitempty"`
	EvaluatorGoVersion               string                `json:"evaluator_go_version,omitempty"`
	EvaluatorPlatform                string                `json:"evaluator_platform,omitempty"`
	InputSHA256          string                `json:"input_sha256"`
	SnapshotSHA256       string                `json:"snapshot_sha256"`
	EvaluationStatus     string                `json:"evaluation_status"`
	InputSnapshot        json.RawMessage       `json:"input_snapshot"`
	EvaluationSnapshot   json.RawMessage       `json:"evaluation_snapshot"`
	AssessmentRevisions  []AssessmentRevision  `json:"assessment_revisions"`
	EvidenceFingerprints []EvidenceFingerprint `json:"evidence_fingerprints"`
	IntegrityStatus      string                `json:"integrity_status,omitempty"`
	ActorSubject         string                `json:"actor_subject"`
	RequestID            string                `json:"request_id,omitempty"`
	CreatedAt            string                `json:"created_at"`
}

type Summary struct {
	ID               string `json:"id"`
	InvestigationID  string `json:"investigation_id"`
	CaseID           string `json:"case_id"`
	SchemaVersion    string `json:"schema_version"`
	ManifestVersion  string `json:"manifest_version"`
	ManifestSHA256   string `json:"manifest_sha256"`
	EvaluatorVersion                 string `json:"evaluator_version"`
	EvaluatorContractSHA256         string `json:"evaluator_contract_sha256,omitempty"`
	EvaluatorImplementationRevision string `json:"evaluator_implementation_revision,omitempty"`
	EvaluatorManifestCatalogSHA256 string `json:"evaluator_manifest_catalog_sha256,omitempty"`
	EvaluatorSourceRevision         string `json:"evaluator_source_revision,omitempty"`
	EvaluatorSourceDirty             string `json:"evaluator_source_dirty,omitempty"`
	EvaluatorGoVersion               string `json:"evaluator_go_version,omitempty"`
	EvaluatorPlatform                string `json:"evaluator_platform,omitempty"`
	InputSHA256      string `json:"input_sha256"`
	SnapshotSHA256   string `json:"snapshot_sha256"`
	EvaluationStatus string `json:"evaluation_status"`
	ActorSubject     string `json:"actor_subject"`
	CreatedAt        string `json:"created_at"`
}

type ReevaluateInput struct {
	InvestigationID string
	SnapshotID string
	Reason string
	ActorSubject string
	RequestID string
}

type ReevaluationCreateInput struct {
	InvestigationID string
	ProjectID string
	SnapshotID string
	SourceSnapshotSHA256 string
	ManifestSHA256 string
	EvaluatorVersion                 string
	EvaluatorContractSHA256         string
	EvaluatorImplementationRevision string
	EvaluatorManifestCatalogSHA256 string
	EvaluatorSourceRevision         string
	EvaluatorSourceDirty             string
	EvaluatorGoVersion               string
	EvaluatorPlatform                string
	EvaluationStatus string
	EvaluationResult json.RawMessage
	ResultSHA256 string
	Reason string
	ActorSubject string
	RequestID string
}

type Reevaluation struct {
	ID string `json:"id"`
	InvestigationID string `json:"investigation_id"`
	ProjectID string `json:"project_id"`
	SnapshotID string `json:"snapshot_id"`
	SourceSnapshotSHA256 string `json:"source_snapshot_sha256"`
	ManifestSHA256 string `json:"manifest_sha256"`
	EvaluatorVersion                 string          `json:"evaluator_version"`
	EvaluatorContractSHA256         string          `json:"evaluator_contract_sha256,omitempty"`
	EvaluatorImplementationRevision string          `json:"evaluator_implementation_revision,omitempty"`
	EvaluatorManifestCatalogSHA256 string          `json:"evaluator_manifest_catalog_sha256,omitempty"`
	EvaluatorSourceRevision         string          `json:"evaluator_source_revision,omitempty"`
	EvaluatorSourceDirty             string          `json:"evaluator_source_dirty,omitempty"`
	EvaluatorGoVersion               string          `json:"evaluator_go_version,omitempty"`
	EvaluatorPlatform                string          `json:"evaluator_platform,omitempty"`
	EvaluationStatus string `json:"evaluation_status"`
	EvaluationResult json.RawMessage `json:"evaluation_result"`
	ResultSHA256 string `json:"result_sha256"`
	Reason string `json:"reason"`
	ActorSubject string `json:"actor_subject"`
	RequestID string `json:"request_id,omitempty"`
	IntegrityStatus string `json:"integrity_status,omitempty"`
	CreatedAt string `json:"created_at"`
}
