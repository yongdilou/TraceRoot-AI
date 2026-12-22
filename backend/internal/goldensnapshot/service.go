package goldensnapshot

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/goldencase"
	"regexp"
	"sort"
	"strings"
)

var (
	ErrUnavailable = errors.New("golden-case snapshot repository is not configured")
	ErrInvalidInput = errors.New("invalid golden-case evaluation snapshot input")
	ErrNotFound = errors.New("golden-case evaluation snapshot not found")
	ErrSnapshotIntegrity = errors.New("golden-case evaluation snapshot integrity verification failed")
	ErrEvaluatorUnavailable = errors.New("the snapshot evaluator version is not available for re-evaluation")
	ErrSnapshotInputInvalid = errors.New("golden-case evaluation snapshot does not contain a valid historical evaluator input")
	ErrEvaluatorIdentityUnavailable = errors.New("the snapshot has no verifiable evaluator contract identity")
	ErrEvaluatorContractConflict = errors.New("the evaluator contract registry contains conflicting identity material")
	uuidPattern = regexp.MustCompile(`^[a-fA-F0-9]{8}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{12}$`)
	subjectPattern = regexp.MustCompile(`^[^\r\n\x00]{1,256}$`)
	hashPattern = regexp.MustCompile(`^[a-fA-F0-9]{64}$`)
)

const maxSnapshotBytes = 8 << 20

type Repository interface {
	Record(context.Context, CreateInput) (Snapshot, error)
	ListLatest(context.Context, string, string, int) ([]Summary, error)
	GetByID(context.Context, string, string) (Snapshot, error)
}

type EvaluatorContractRepository interface {
	RegisterEvaluatorContract(context.Context, goldencase.EvaluatorContract) error
}

type Service struct {
	repository Repository
	evaluatorIdentity goldencase.EvaluatorIdentity
	identityErr error
}

type snapshotHashMaterial struct {
	SchemaVersion string `json:"schema_version"`
	InvestigationID string `json:"investigation_id"`
	CaseID string `json:"case_id"`
	ManifestVersion string `json:"manifest_version"`
	ManifestSHA256 string `json:"manifest_sha256"`
	EvaluatorVersion string `json:"evaluator_version"`
	EvaluatorContractSHA256 string `json:"evaluator_contract_sha256,omitempty"`
	EvaluatorImplementationRevision string `json:"evaluator_implementation_revision,omitempty"`
	EvaluatorManifestCatalogSHA256 string `json:"evaluator_manifest_catalog_sha256,omitempty"`
	EvaluatorSourceRevision string `json:"evaluator_source_revision,omitempty"`
	EvaluatorSourceDirty string `json:"evaluator_source_dirty,omitempty"`
	EvaluatorGoVersion string `json:"evaluator_go_version,omitempty"`
	EvaluatorPlatform string `json:"evaluator_platform,omitempty"`
	EvaluationStatus string `json:"evaluation_status"`
	InputSHA256 string `json:"input_sha256"`
	EvaluationSnapshot json.RawMessage `json:"evaluation_snapshot"`
	AssessmentRevisions []AssessmentRevision `json:"assessment_revisions"`
	EvidenceFingerprints []EvidenceFingerprint `json:"evidence_fingerprints"`
	ActorSubject string `json:"actor_subject"`
	RequestID string `json:"request_id"`
}

func NewService(repository Repository) *Service {
	catalog, err := goldencase.LoadCatalog()
	if err != nil { return &Service{repository: repository, identityErr: err} }
	identity, err := catalog.EvaluatorIdentity()
	return &Service{repository: repository, evaluatorIdentity: identity, identityErr: err}
}

func NewServiceWithIdentity(repository Repository, identity goldencase.EvaluatorIdentity) *Service {
	return &Service{repository: repository, evaluatorIdentity: identity}
}

func (s *Service) EvaluatorIdentity() (goldencase.EvaluatorIdentity, error) {
	if s == nil || s.identityErr != nil {
		if s != nil && s.identityErr != nil { return goldencase.EvaluatorIdentity{}, s.identityErr }
		return goldencase.EvaluatorIdentity{}, ErrEvaluatorIdentityUnavailable
	}
	if !hashPattern.MatchString(s.evaluatorIdentity.Contract.SHA256) ||
		!hashPattern.MatchString(s.evaluatorIdentity.Contract.ManifestCatalogSHA256) ||
		s.evaluatorIdentity.Contract.EvaluatorVersion != EvaluatorVersion ||
		s.evaluatorIdentity.Contract.ImplementationRevision == "" ||
		len(s.evaluatorIdentity.Contract.Descriptor) == 0 {
		return goldencase.EvaluatorIdentity{}, ErrEvaluatorIdentityUnavailable
	}
	return s.evaluatorIdentity, nil
}

func (s *Service) RegisterEvaluatorContract(ctx context.Context) error {
	identity, err := s.EvaluatorIdentity()
	if err != nil { return fmt.Errorf("%w: %v", ErrEvaluatorIdentityUnavailable, err) }
	repository, ok := s.repository.(EvaluatorContractRepository)
	if !ok { return ErrUnavailable }
	return repository.RegisterEvaluatorContract(ctx, identity.Contract)
}

func (s *Service) Enabled() bool { return s != nil && s.repository != nil }

func (s *Service) ReevaluationEnabled() bool {
	if !s.Enabled() { return false }
	_, ok := s.repository.(ReevaluationRepository)
	return ok
}

func (s *Service) Create(ctx context.Context, input CreateInput) (Snapshot, error) {
	if !s.Enabled() { return Snapshot{}, ErrUnavailable }
	input.InvestigationID = strings.TrimSpace(input.InvestigationID)
	input.CaseID = strings.TrimSpace(input.CaseID)
	input.ManifestVersion = strings.TrimSpace(input.ManifestVersion)
	input.ManifestSHA256 = strings.ToLower(strings.TrimSpace(input.ManifestSHA256))
	input.EvaluatorVersion = strings.TrimSpace(input.EvaluatorVersion)
	input.ActorSubject = strings.TrimSpace(input.ActorSubject)
	input.RequestID = strings.TrimSpace(input.RequestID)

	identity, identityErr := s.EvaluatorIdentity()
	if identityErr != nil { return Snapshot{}, identityErr }
	if input.EvaluatorVersion != identity.Contract.EvaluatorVersion { return Snapshot{}, ErrEvaluatorUnavailable }
	input.EvaluatorContractSHA256 = identity.Contract.SHA256
	input.EvaluatorImplementationRevision = identity.Contract.ImplementationRevision
	input.EvaluatorManifestCatalogSHA256 = identity.Contract.ManifestCatalogSHA256
	input.EvaluatorSourceRevision = identity.SourceRevision
	input.EvaluatorSourceDirty = identity.SourceDirty
	input.EvaluatorGoVersion = identity.GoVersion
	input.EvaluatorPlatform = identity.Platform

	if !uuidPattern.MatchString(input.InvestigationID) ||
		len(input.CaseID) < 3 || len(input.CaseID) > 80 ||
		len(input.ManifestVersion) == 0 || len(input.ManifestVersion) > 80 ||
		!hashPattern.MatchString(input.ManifestSHA256) ||
		input.EvaluatorVersion != EvaluatorVersion ||
		!subjectPattern.MatchString(input.ActorSubject) ||
		len(input.RequestID) > 128 ||
		!jsonObject(input.InputSnapshot) || !jsonObject(input.EvaluationSnapshot) ||
		len(input.InputSnapshot)+len(input.EvaluationSnapshot) > maxSnapshotBytes ||
		len(input.AssessmentRevisions) > 100 || len(input.EvidenceFingerprints) > 5000 {
		return Snapshot{}, ErrInvalidInput
	}

	var evaluationHeader struct {
		Evaluation struct { Status string `json:"status"` } `json:"evaluation"`
	}
	if err := json.Unmarshal(input.EvaluationSnapshot, &evaluationHeader); err != nil {
		return Snapshot{}, ErrInvalidInput
	}
	input.EvaluationStatus = evaluationHeader.Evaluation.Status
	switch input.EvaluationStatus {
	case "READY_FOR_HUMAN_REVIEW", "INCONCLUSIVE", "REJECTED":
	default:
		return Snapshot{}, ErrInvalidInput
	}

	input.AssessmentRevisions = append([]AssessmentRevision{}, input.AssessmentRevisions...)
	sort.Slice(input.AssessmentRevisions, func(i, j int) bool {
		if input.AssessmentRevisions[i].CheckID == input.AssessmentRevisions[j].CheckID {
			return input.AssessmentRevisions[i].AssessmentID < input.AssessmentRevisions[j].AssessmentID
		}
		return input.AssessmentRevisions[i].CheckID < input.AssessmentRevisions[j].CheckID
	})
	for _, revision := range input.AssessmentRevisions {
		if !uuidPattern.MatchString(revision.AssessmentID) || revision.CaseID != input.CaseID ||
			len(revision.CheckID) < 2 || len(revision.CheckID) > 80 || revision.RevisionNo < 1 {
			return Snapshot{}, ErrInvalidInput
		}
	}

	input.EvidenceFingerprints = append([]EvidenceFingerprint{}, input.EvidenceFingerprints...)
	sort.Slice(input.EvidenceFingerprints, func(i, j int) bool {
		return input.EvidenceFingerprints[i].EvidenceID < input.EvidenceFingerprints[j].EvidenceID
	})
	lastEvidenceID := ""
	for i := range input.EvidenceFingerprints {
		item := &input.EvidenceFingerprints[i]
		if !uuidPattern.MatchString(item.EvidenceID) || item.EvidenceID == lastEvidenceID ||
			(item.ContentHash != "" && !hashPattern.MatchString(item.ContentHash)) ||
			len(item.EvidenceType) > 80 || len(item.SourceVersion) > 256 ||
			len(item.LifecycleStatus) > 40 || len(item.TaintLabels) > 100 {
			return Snapshot{}, ErrInvalidInput
		}
		lastEvidenceID = item.EvidenceID
		item.TaintLabels = append([]string(nil), item.TaintLabels...)
		sort.Strings(item.TaintLabels)
	}
	if !json.Valid(input.InputSnapshot) || !json.Valid(input.EvaluationSnapshot) {
		return Snapshot{}, ErrInvalidInput
	}

	inputSum := sha256.Sum256(input.InputSnapshot)
	inputHash := hex.EncodeToString(inputSum[:])
	material, err := json.Marshal(snapshotHashMaterial{
		SchemaVersion: SnapshotSchemaVersion,
		InvestigationID: input.InvestigationID,
		CaseID: input.CaseID,
		ManifestVersion: input.ManifestVersion,
		ManifestSHA256: input.ManifestSHA256,
		EvaluatorVersion: input.EvaluatorVersion,
		EvaluatorContractSHA256: input.EvaluatorContractSHA256,
		EvaluatorImplementationRevision: input.EvaluatorImplementationRevision,
		EvaluatorManifestCatalogSHA256: input.EvaluatorManifestCatalogSHA256,
		EvaluatorSourceRevision: input.EvaluatorSourceRevision,
		EvaluatorSourceDirty: input.EvaluatorSourceDirty,
		EvaluatorGoVersion: input.EvaluatorGoVersion,
		EvaluatorPlatform: input.EvaluatorPlatform,
		EvaluationStatus: input.EvaluationStatus,
		InputSHA256: inputHash,
		EvaluationSnapshot: input.EvaluationSnapshot,
		AssessmentRevisions: input.AssessmentRevisions,
		EvidenceFingerprints: input.EvidenceFingerprints,
		ActorSubject: input.ActorSubject,
		RequestID: input.RequestID,
	})
	if err != nil { return Snapshot{}, fmt.Errorf("encode snapshot hash envelope: %w", err) }
	snapshotSum := sha256.Sum256(material)
	snapshotHash := hex.EncodeToString(snapshotSum[:])

	candidate := Snapshot{
		InvestigationID: input.InvestigationID,
		CaseID: input.CaseID,
		SchemaVersion: SnapshotSchemaVersion,
		ManifestVersion: input.ManifestVersion,
		ManifestSHA256: input.ManifestSHA256,
		EvaluatorVersion: input.EvaluatorVersion,
		EvaluatorContractSHA256: input.EvaluatorContractSHA256,
		EvaluatorImplementationRevision: input.EvaluatorImplementationRevision,
		EvaluatorManifestCatalogSHA256: input.EvaluatorManifestCatalogSHA256,
		EvaluatorSourceRevision: input.EvaluatorSourceRevision,
		EvaluatorSourceDirty: input.EvaluatorSourceDirty,
		EvaluatorGoVersion: input.EvaluatorGoVersion,
		EvaluatorPlatform: input.EvaluatorPlatform,
		InputSHA256: inputHash,
		SnapshotSHA256: snapshotHash,
		EvaluationStatus: input.EvaluationStatus,
		InputSnapshot: input.InputSnapshot,
		EvaluationSnapshot: input.EvaluationSnapshot,
		AssessmentRevisions: input.AssessmentRevisions,
		EvidenceFingerprints: input.EvidenceFingerprints,
		ActorSubject: input.ActorSubject,
		RequestID: input.RequestID,
	}
	if VerifyIntegrity(candidate) != "VERIFIED" {
		return Snapshot{}, ErrInvalidInput
	}

	created, err := s.repository.Record(ctx, CreateInput{
		InputHash: inputHash,
		SnapshotHash: snapshotHash,
		InvestigationID: input.InvestigationID,
		CaseID: input.CaseID,
		ManifestVersion: input.ManifestVersion,
		ManifestSHA256: input.ManifestSHA256,
		EvaluatorVersion: input.EvaluatorVersion,
		EvaluatorContractSHA256: input.EvaluatorContractSHA256,
		EvaluatorImplementationRevision: input.EvaluatorImplementationRevision,
		EvaluatorManifestCatalogSHA256: input.EvaluatorManifestCatalogSHA256,
		EvaluatorSourceRevision: input.EvaluatorSourceRevision,
		EvaluatorSourceDirty: input.EvaluatorSourceDirty,
		EvaluatorGoVersion: input.EvaluatorGoVersion,
		EvaluatorPlatform: input.EvaluatorPlatform,
		InputSnapshot: append(json.RawMessage(nil), input.InputSnapshot...),
		EvaluationSnapshot: append(json.RawMessage(nil), input.EvaluationSnapshot...),
		EvaluationStatus: input.EvaluationStatus,
		AssessmentRevisions: input.AssessmentRevisions,
		EvidenceFingerprints: input.EvidenceFingerprints,
		ActorSubject: input.ActorSubject,
		RequestID: input.RequestID,
	})
	if err != nil { return Snapshot{}, err }
	created.IntegrityStatus = VerifyIntegrity(created)
	return created, nil
}

// VerifyIntegrity checks the exact persisted input bytes, embedded manifest,
// evaluator result envelope, assessment references and evidence fingerprints.
// VERIFIED means the stored hashes are internally consistent, not signed or trusted.
func VerifyIntegrity(item Snapshot) string {
	if item.SchemaVersion != SnapshotSchemaVersion ||
		strings.TrimSpace(item.EvaluatorVersion) == "" || len(item.EvaluatorVersion) > 80 {
		return "BROKEN"
	}
	if item.EvaluatorContractSHA256 != "" {
		if !hashPattern.MatchString(item.EvaluatorContractSHA256) ||
			!hashPattern.MatchString(item.EvaluatorManifestCatalogSHA256) ||
			strings.TrimSpace(item.EvaluatorImplementationRevision) == "" ||
			len(item.EvaluatorImplementationRevision) > 40 ||
			(item.EvaluatorSourceRevision != "" && !goldencase.IsFullRevision(item.EvaluatorSourceRevision)) ||
			(item.EvaluatorSourceDirty != "true" && item.EvaluatorSourceDirty != "false" && item.EvaluatorSourceDirty != "UNKNOWN") ||
			len(item.EvaluatorGoVersion) > 80 || len(item.EvaluatorPlatform) > 80 {
			return "BROKEN"
		}
	} else if item.EvaluatorImplementationRevision != "" || item.EvaluatorManifestCatalogSHA256 != "" ||
		item.EvaluatorSourceRevision != "" || item.EvaluatorSourceDirty != "" ||
		item.EvaluatorGoVersion != "" || item.EvaluatorPlatform != "" {
		return "BROKEN"
	}
	inputSum := sha256.Sum256(item.InputSnapshot)
	if hex.EncodeToString(inputSum[:]) != item.InputSHA256 { return "BROKEN" }

	var inputHeader struct { Manifest json.RawMessage `json:"manifest"` }
	if json.Unmarshal(item.InputSnapshot, &inputHeader) != nil || len(inputHeader.Manifest) == 0 {
		return "BROKEN"
	}
	var manifestHeader struct {
		ID string `json:"id"`
		SchemaVersion string `json:"schema_version"`
	}
	if json.Unmarshal(inputHeader.Manifest, &manifestHeader) != nil ||
		manifestHeader.ID != item.CaseID || manifestHeader.SchemaVersion != item.ManifestVersion {
		return "BROKEN"
	}
	manifestSum := sha256.Sum256(inputHeader.Manifest)
	if hex.EncodeToString(manifestSum[:]) != item.ManifestSHA256 { return "BROKEN" }

	var evaluationHeader struct {
		SchemaVersion string `json:"schema_version"`
		Case struct {
			ID string `json:"id"`
			SchemaVersion string `json:"schema_version"`
		} `json:"case"`
		Evaluation struct {
			SchemaVersion string `json:"schema_version"`
			CaseID string `json:"case_id"`
			Status string `json:"status"`
		} `json:"evaluation"`
	}
	if json.Unmarshal(item.EvaluationSnapshot, &evaluationHeader) != nil ||
		evaluationHeader.SchemaVersion != "traceroot.golden-case-preview.v1" ||
		evaluationHeader.Case.ID != item.CaseID ||
		evaluationHeader.Case.SchemaVersion != item.ManifestVersion ||
		evaluationHeader.Evaluation.SchemaVersion != "traceroot.golden-case-evaluation.v1" ||
		evaluationHeader.Evaluation.CaseID != item.CaseID ||
		evaluationHeader.Evaluation.Status != item.EvaluationStatus {
		return "BROKEN"
	}

	material, err := json.Marshal(snapshotHashMaterial{
		SchemaVersion: item.SchemaVersion,
		InvestigationID: item.InvestigationID,
		CaseID: item.CaseID,
		ManifestVersion: item.ManifestVersion,
		ManifestSHA256: item.ManifestSHA256,
		EvaluatorVersion: item.EvaluatorVersion,
		EvaluatorContractSHA256: item.EvaluatorContractSHA256,
		EvaluatorImplementationRevision: item.EvaluatorImplementationRevision,
		EvaluatorManifestCatalogSHA256: item.EvaluatorManifestCatalogSHA256,
		EvaluatorSourceRevision: item.EvaluatorSourceRevision,
		EvaluatorSourceDirty: item.EvaluatorSourceDirty,
		EvaluatorGoVersion: item.EvaluatorGoVersion,
		EvaluatorPlatform: item.EvaluatorPlatform,
		EvaluationStatus: item.EvaluationStatus,
		InputSHA256: item.InputSHA256,
		EvaluationSnapshot: item.EvaluationSnapshot,
		AssessmentRevisions: item.AssessmentRevisions,
		EvidenceFingerprints: item.EvidenceFingerprints,
		ActorSubject: item.ActorSubject,
		RequestID: item.RequestID,
	})
	if err != nil { return "BROKEN" }
	sum := sha256.Sum256(material)
	if hex.EncodeToString(sum[:]) != item.SnapshotSHA256 { return "BROKEN" }
	return "VERIFIED"
}

func (s *Service) ListLatest(ctx context.Context, investigationID, caseID string, limit int) ([]Summary, error) {
	if !s.Enabled() { return nil, ErrUnavailable }
	investigationID, caseID = strings.TrimSpace(investigationID), strings.TrimSpace(caseID)
	if !uuidPattern.MatchString(investigationID) || len(caseID) < 3 || len(caseID) > 80 || limit < 1 || limit > 50 {
		return nil, ErrInvalidInput
	}
	items, err := s.repository.ListLatest(ctx, investigationID, caseID, limit)
	if err != nil { return nil, err }
	if items == nil { items = []Summary{} }
	return items, nil
}

func (s *Service) GetByID(ctx context.Context, investigationID, snapshotID string) (Snapshot, error) {
	if !s.Enabled() { return Snapshot{}, ErrUnavailable }
	investigationID, snapshotID = strings.TrimSpace(investigationID), strings.TrimSpace(snapshotID)
	if !uuidPattern.MatchString(investigationID) || !uuidPattern.MatchString(snapshotID) {
		return Snapshot{}, ErrNotFound
	}
	item, err := s.repository.GetByID(ctx, investigationID, snapshotID)
	if err != nil { return Snapshot{}, err }
	item.IntegrityStatus = VerifyIntegrity(item)
	return item, nil
}

func jsonObject(raw json.RawMessage) bool {
	trimmed := strings.TrimSpace(string(raw))
	return len(trimmed) > 1 && strings.HasPrefix(trimmed, "{") && json.Valid(raw)
}


const (
	SnapshotInputSchemaVersionV2 = "traceroot.golden-case-evaluation-input.v2"
	SnapshotInputSchemaVersion = "traceroot.golden-case-evaluation-input.v3"
	SnapshotConsistencyModelSequentialReads = "SEQUENTIAL_READS_NOT_GLOBAL_REPEATABLE_READ"
	SnapshotConsistencyModelDoubleCollect = "DOUBLE_COLLECT_EQUAL_READ_SET_NOT_GLOBAL_REPEATABLE_READ"
	SnapshotConsistencyStatusMatchedTwoPasses = "READ_SET_MATCHED_TWO_PASSES"
)

type ReevaluationRepository interface {
	RecordReevaluation(context.Context, ReevaluationCreateInput) (Reevaluation, error)
	ListReevaluations(context.Context, string, string, int) ([]Reevaluation, error)
}

type reevaluationHashMaterial struct {
	InvestigationID string `json:"investigation_id"`
	ProjectID string `json:"project_id"`
	SnapshotID string `json:"snapshot_id"`
	SourceSnapshotSHA256 string `json:"source_snapshot_sha256"`
	ManifestSHA256 string `json:"manifest_sha256"`
	EvaluatorVersion string `json:"evaluator_version"`
	EvaluatorContractSHA256 string `json:"evaluator_contract_sha256,omitempty"`
	EvaluatorImplementationRevision string `json:"evaluator_implementation_revision,omitempty"`
	EvaluatorManifestCatalogSHA256 string `json:"evaluator_manifest_catalog_sha256,omitempty"`
	EvaluatorSourceRevision string `json:"evaluator_source_revision,omitempty"`
	EvaluatorSourceDirty string `json:"evaluator_source_dirty,omitempty"`
	EvaluatorGoVersion string `json:"evaluator_go_version,omitempty"`
	EvaluatorPlatform string `json:"evaluator_platform,omitempty"`
	EvaluationStatus string `json:"evaluation_status"`
	EvaluationResult json.RawMessage `json:"evaluation_result"`
	Reason string `json:"reason"`
	ActorSubject string `json:"actor_subject"`
	RequestID string `json:"request_id"`
}

type historicalSnapshotInput struct {
	SchemaVersion string `json:"schema_version"`
	CaptureStartedAt time.Time `json:"capture_started_at"`
	CaptureCompletedAt time.Time `json:"capture_completed_at"`
	VerificationPassStartedAt time.Time `json:"verification_pass_started_at"`
	VerificationPassCompletedAt time.Time `json:"verification_pass_completed_at"`
	ConsistencyModel string `json:"consistency_model"`
	ConsistencyStatus string `json:"consistency_status"`
	ReadSetSHA256 string `json:"read_set_sha256"`
	VerificationReadSetSHA256 string `json:"verification_read_set_sha256"`
	Manifest json.RawMessage `json:"manifest"`
	Report json.RawMessage `json:"report"`
}

func validHistoricalSnapshotInput(captured historicalSnapshotInput) bool {
	if captured.CaptureStartedAt.IsZero() || captured.CaptureCompletedAt.IsZero() ||
		captured.CaptureCompletedAt.Before(captured.CaptureStartedAt) ||
		len(captured.Manifest) == 0 || len(captured.Report) == 0 {
		return false
	}
	switch captured.SchemaVersion {
	case SnapshotInputSchemaVersionV2:
		// Backward compatibility: historical v2 snapshots recorded a bounded
		// sequential-read observation window but had no second-pass read-set hash.
		return captured.ConsistencyModel == SnapshotConsistencyModelSequentialReads
	case SnapshotInputSchemaVersion:
		if captured.ConsistencyModel != SnapshotConsistencyModelDoubleCollect ||
			captured.ConsistencyStatus != SnapshotConsistencyStatusMatchedTwoPasses ||
			captured.VerificationPassStartedAt.IsZero() || captured.VerificationPassCompletedAt.IsZero() ||
			captured.VerificationPassStartedAt.Before(captured.CaptureStartedAt) ||
			captured.VerificationPassCompletedAt.Before(captured.VerificationPassStartedAt) ||
			captured.CaptureCompletedAt.Before(captured.VerificationPassCompletedAt) ||
			!hashPattern.MatchString(captured.ReadSetSHA256) ||
			!hashPattern.MatchString(captured.VerificationReadSetSHA256) ||
			!strings.EqualFold(captured.ReadSetSHA256, captured.VerificationReadSetSHA256) {
			return false
		}
		return true
	default:
		return false
	}
}

func (s *Service) Reevaluate(ctx context.Context, input ReevaluateInput) (Reevaluation, error) {
	if !s.Enabled() { return Reevaluation{}, ErrUnavailable }
	repository, ok := s.repository.(ReevaluationRepository)
	if !ok { return Reevaluation{}, ErrUnavailable }

	input.InvestigationID = strings.TrimSpace(input.InvestigationID)
	input.SnapshotID = strings.TrimSpace(input.SnapshotID)
	input.Reason = strings.TrimSpace(input.Reason)
	input.ActorSubject = strings.TrimSpace(input.ActorSubject)
	input.RequestID = strings.TrimSpace(input.RequestID)
	if !uuidPattern.MatchString(input.InvestigationID) || !uuidPattern.MatchString(input.SnapshotID) ||
		len(input.Reason) < 10 || len(input.Reason) > 2000 ||
		!subjectPattern.MatchString(input.ActorSubject) || len(input.RequestID) > 128 {
		return Reevaluation{}, ErrInvalidInput
	}

	snapshot, err := s.GetByID(ctx, input.InvestigationID, input.SnapshotID)
	if err != nil { return Reevaluation{}, err }
	if snapshot.IntegrityStatus != "VERIFIED" { return Reevaluation{}, ErrSnapshotIntegrity }
	if snapshot.EvaluatorVersion != EvaluatorVersion { return Reevaluation{}, ErrEvaluatorUnavailable }
	identity, identityErr := s.EvaluatorIdentity()
	if identityErr != nil { return Reevaluation{}, ErrEvaluatorIdentityUnavailable }
	if snapshot.EvaluatorContractSHA256 == "" { return Reevaluation{}, ErrEvaluatorIdentityUnavailable }
	if snapshot.EvaluatorContractSHA256 != identity.Contract.SHA256 {
		return Reevaluation{}, ErrEvaluatorUnavailable
	}

	var capturedFields map[string]json.RawMessage
	if err := json.Unmarshal(snapshot.InputSnapshot, &capturedFields); err != nil || capturedFields == nil {
		return Reevaluation{}, ErrSnapshotInputInvalid
	}
	var captured historicalSnapshotInput
	if err := json.Unmarshal(snapshot.InputSnapshot, &captured); err != nil || !validHistoricalSnapshotInput(captured) {
		return Reevaluation{}, ErrSnapshotInputInvalid
	}

	var manifest goldencase.Manifest
	manifestDecoder := json.NewDecoder(bytes.NewReader(captured.Manifest))
	manifestDecoder.DisallowUnknownFields()
	if err := manifestDecoder.Decode(&manifest); err != nil {
		return Reevaluation{}, ErrSnapshotInputInvalid
	}
	if err := manifestDecoder.Decode(new(any)); err != io.EOF {
		return Reevaluation{}, ErrSnapshotInputInvalid
	}
	manifestSum := sha256.Sum256(captured.Manifest)
	manifestDigest := hex.EncodeToString(manifestSum[:])
	if manifestDigest != snapshot.ManifestSHA256 ||
		manifest.SchemaVersion != snapshot.ManifestVersion ||
		manifest.ID != snapshot.CaseID ||
		manifest.SchemaVersion != goldencase.ManifestSchemaVersion {
		return Reevaluation{}, ErrSnapshotInputInvalid
	}

	var report goldencase.Report
	reportDecoder := json.NewDecoder(bytes.NewReader(captured.Report))
	reportDecoder.DisallowUnknownFields()
	if err := reportDecoder.Decode(&report); err != nil {
		return Reevaluation{}, ErrSnapshotInputInvalid
	}
	if err := reportDecoder.Decode(new(any)); err != io.EOF || report.CaseID != snapshot.CaseID {
		return Reevaluation{}, ErrSnapshotInputInvalid
	}

	catalog, err := goldencase.NewCatalogFromManifests(manifest)
	if err != nil { return Reevaluation{}, fmt.Errorf("%w: %v", ErrSnapshotInputInvalid, err) }
	evaluation, err := catalog.Evaluate(report)
	if err != nil { return Reevaluation{}, fmt.Errorf("%w: %v", ErrSnapshotInputInvalid, err) }
	evaluationBytes, err := json.Marshal(evaluation)
	if err != nil { return Reevaluation{}, fmt.Errorf("encode historical re-evaluation result: %w", err) }

	material, err := json.Marshal(reevaluationHashMaterial{
		InvestigationID: snapshot.InvestigationID,
		ProjectID: snapshot.ProjectID,
		SnapshotID: snapshot.ID,
		SourceSnapshotSHA256: snapshot.SnapshotSHA256,
		ManifestSHA256: snapshot.ManifestSHA256,
		EvaluatorVersion: EvaluatorVersion,
		EvaluatorContractSHA256: identity.Contract.SHA256,
		EvaluatorImplementationRevision: identity.Contract.ImplementationRevision,
		EvaluatorManifestCatalogSHA256: identity.Contract.ManifestCatalogSHA256,
		EvaluatorSourceRevision: identity.SourceRevision,
		EvaluatorSourceDirty: identity.SourceDirty,
		EvaluatorGoVersion: identity.GoVersion,
		EvaluatorPlatform: identity.Platform,
		EvaluationStatus: string(evaluation.Status),
		EvaluationResult: evaluationBytes,
		Reason: input.Reason,
		ActorSubject: input.ActorSubject,
		RequestID: input.RequestID,
	})
	if err != nil { return Reevaluation{}, fmt.Errorf("encode re-evaluation hash envelope: %w", err) }
	resultSum := sha256.Sum256(material)
	resultHash := hex.EncodeToString(resultSum[:])

	created, err := repository.RecordReevaluation(ctx, ReevaluationCreateInput{
		InvestigationID: snapshot.InvestigationID,
		ProjectID: snapshot.ProjectID,
		SnapshotID: snapshot.ID,
		SourceSnapshotSHA256: snapshot.SnapshotSHA256,
		ManifestSHA256: snapshot.ManifestSHA256,
		EvaluatorVersion: EvaluatorVersion,
		EvaluatorContractSHA256: identity.Contract.SHA256,
		EvaluatorImplementationRevision: identity.Contract.ImplementationRevision,
		EvaluatorManifestCatalogSHA256: identity.Contract.ManifestCatalogSHA256,
		EvaluatorSourceRevision: identity.SourceRevision,
		EvaluatorSourceDirty: identity.SourceDirty,
		EvaluatorGoVersion: identity.GoVersion,
		EvaluatorPlatform: identity.Platform,
		EvaluationStatus: string(evaluation.Status),
		EvaluationResult: evaluationBytes,
		ResultSHA256: resultHash,
		Reason: input.Reason,
		ActorSubject: input.ActorSubject,
		RequestID: input.RequestID,
	})
	if err != nil { return Reevaluation{}, err }
	created.IntegrityStatus = VerifyReevaluationIntegrity(created)
	return created, nil
}

func VerifyReevaluationIntegrity(item Reevaluation) string {
	if !uuidPattern.MatchString(item.InvestigationID) || !uuidPattern.MatchString(item.ProjectID) || !uuidPattern.MatchString(item.SnapshotID) ||
		!hashPattern.MatchString(item.SourceSnapshotSHA256) || !hashPattern.MatchString(item.ManifestSHA256) ||
		!hashPattern.MatchString(item.ResultSHA256) || !jsonObject(item.EvaluationResult) ||
		len(item.EvaluatorVersion) == 0 || len(item.EvaluatorVersion) > 80 ||
		len(item.Reason) < 10 || len(item.Reason) > 2000 ||
		!subjectPattern.MatchString(item.ActorSubject) || len(item.RequestID) > 128 {
		return "BROKEN"
	}
	if item.EvaluatorContractSHA256 != "" {
		if !hashPattern.MatchString(item.EvaluatorContractSHA256) ||
			!hashPattern.MatchString(item.EvaluatorManifestCatalogSHA256) ||
			strings.TrimSpace(item.EvaluatorImplementationRevision) == "" ||
			(item.EvaluatorSourceRevision != "" && !goldencase.IsFullRevision(item.EvaluatorSourceRevision)) ||
			(item.EvaluatorSourceDirty != "true" && item.EvaluatorSourceDirty != "false" && item.EvaluatorSourceDirty != "UNKNOWN") {
			return "BROKEN"
		}
	} else if item.EvaluatorImplementationRevision != "" || item.EvaluatorManifestCatalogSHA256 != "" ||
		item.EvaluatorSourceRevision != "" || item.EvaluatorSourceDirty != "" ||
		item.EvaluatorGoVersion != "" || item.EvaluatorPlatform != "" {
		return "BROKEN"
	}
	var evaluation struct { Status string `json:"status"` }
	if json.Unmarshal(item.EvaluationResult, &evaluation) != nil || evaluation.Status != item.EvaluationStatus {
		return "BROKEN"
	}
	material, err := json.Marshal(reevaluationHashMaterial{
		InvestigationID: item.InvestigationID,
		ProjectID: item.ProjectID,
		SnapshotID: item.SnapshotID,
		SourceSnapshotSHA256: item.SourceSnapshotSHA256,
		ManifestSHA256: item.ManifestSHA256,
		EvaluatorVersion: item.EvaluatorVersion,
		EvaluatorContractSHA256: item.EvaluatorContractSHA256,
		EvaluatorImplementationRevision: item.EvaluatorImplementationRevision,
		EvaluatorManifestCatalogSHA256: item.EvaluatorManifestCatalogSHA256,
		EvaluatorSourceRevision: item.EvaluatorSourceRevision,
		EvaluatorSourceDirty: item.EvaluatorSourceDirty,
		EvaluatorGoVersion: item.EvaluatorGoVersion,
		EvaluatorPlatform: item.EvaluatorPlatform,
		EvaluationStatus: item.EvaluationStatus,
		EvaluationResult: item.EvaluationResult,
		Reason: item.Reason,
		ActorSubject: item.ActorSubject,
		RequestID: item.RequestID,
	})
	if err != nil { return "BROKEN" }
	sum := sha256.Sum256(material)
	if hex.EncodeToString(sum[:]) != item.ResultSHA256 { return "BROKEN" }
	return "VERIFIED"
}

func (s *Service) ListReevaluations(ctx context.Context, investigationID, snapshotID string, limit int) ([]Reevaluation, error) {
	if !s.Enabled() { return nil, ErrUnavailable }
	repository, ok := s.repository.(ReevaluationRepository)
	if !ok { return nil, ErrUnavailable }
	investigationID, snapshotID = strings.TrimSpace(investigationID), strings.TrimSpace(snapshotID)
	if !uuidPattern.MatchString(investigationID) || !uuidPattern.MatchString(snapshotID) || limit < 1 || limit > 50 {
		return nil, ErrInvalidInput
	}
	snapshot, err := s.GetByID(ctx, investigationID, snapshotID)
	if err != nil { return nil, err }
	if snapshot.IntegrityStatus != "VERIFIED" { return nil, ErrSnapshotIntegrity }
	items, err := repository.ListReevaluations(ctx, investigationID, snapshotID, limit)
	if err != nil { return nil, err }
	if items == nil { items = []Reevaluation{} }
	for i := range items {
		items[i].IntegrityStatus = VerifyReevaluationIntegrity(items[i])
		var resultHeader struct { CaseID string `json:"case_id"` }
		if json.Unmarshal(items[i].EvaluationResult, &resultHeader) != nil ||
			resultHeader.CaseID != snapshot.CaseID ||
			items[i].SnapshotID != snapshot.ID ||
			items[i].InvestigationID != snapshot.InvestigationID ||
			items[i].ProjectID != snapshot.ProjectID ||
			items[i].SourceSnapshotSHA256 != snapshot.SnapshotSHA256 ||
			items[i].ManifestSHA256 != snapshot.ManifestSHA256 ||
			items[i].EvaluatorContractSHA256 != snapshot.EvaluatorContractSHA256 {
			items[i].IntegrityStatus = "BROKEN"
		}
	}
	return items, nil
}
