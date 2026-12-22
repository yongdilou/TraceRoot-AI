package goldensnapshot

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

var (
	ErrUnavailable = errors.New("golden-case snapshot repository is not configured")
	ErrInvalidInput = errors.New("invalid golden-case evaluation snapshot input")
	ErrNotFound = errors.New("golden-case evaluation snapshot not found")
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

type Service struct { repository Repository }

type snapshotHashMaterial struct {
	SchemaVersion string `json:"schema_version"`
	InvestigationID string `json:"investigation_id"`
	CaseID string `json:"case_id"`
	ManifestVersion string `json:"manifest_version"`
	ManifestSHA256 string `json:"manifest_sha256"`
	EvaluatorVersion string `json:"evaluator_version"`
	EvaluationStatus string `json:"evaluation_status"`
	InputSHA256 string `json:"input_sha256"`
	EvaluationSnapshot json.RawMessage `json:"evaluation_snapshot"`
	AssessmentRevisions []AssessmentRevision `json:"assessment_revisions"`
	EvidenceFingerprints []EvidenceFingerprint `json:"evidence_fingerprints"`
	ActorSubject string `json:"actor_subject"`
	RequestID string `json:"request_id"`
}

func NewService(repository Repository) *Service { return &Service{repository: repository} }

func (s *Service) Enabled() bool { return s != nil && s.repository != nil }

func (s *Service) Create(ctx context.Context, input CreateInput) (Snapshot, error) {
	if !s.Enabled() { return Snapshot{}, ErrUnavailable }
	input.InvestigationID = strings.TrimSpace(input.InvestigationID)
	input.CaseID = strings.TrimSpace(input.CaseID)
	input.ManifestVersion = strings.TrimSpace(input.ManifestVersion)
	input.ManifestSHA256 = strings.ToLower(strings.TrimSpace(input.ManifestSHA256))
	input.EvaluatorVersion = strings.TrimSpace(input.EvaluatorVersion)
	input.ActorSubject = strings.TrimSpace(input.ActorSubject)
	input.RequestID = strings.TrimSpace(input.RequestID)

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

	if input.AssessmentRevisions == nil { input.AssessmentRevisions = []AssessmentRevision{} }
	input.AssessmentRevisions = append([]AssessmentRevision(nil), input.AssessmentRevisions...)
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

	if input.EvidenceFingerprints == nil { input.EvidenceFingerprints = []EvidenceFingerprint{} }
	input.EvidenceFingerprints = append([]EvidenceFingerprint(nil), input.EvidenceFingerprints...)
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
	if item.SchemaVersion != SnapshotSchemaVersion || item.EvaluatorVersion != EvaluatorVersion {
		return "BROKEN"
	}
	inputSum := sha256.Sum256(item.InputSnapshot)
	if hex.EncodeToString(inputSum[:]) != item.InputSHA256 { return "BROKEN" }

	var inputHeader struct { Manifest json.RawMessage `json:"manifest"` }
	if json.Unmarshal(item.InputSnapshot, &inputHeader) != nil || len(inputHeader.Manifest) == 0 {
		return "BROKEN"
	}
	manifestSum := sha256.Sum256(inputHeader.Manifest)
	if hex.EncodeToString(manifestSum[:]) != item.ManifestSHA256 { return "BROKEN" }

	material, err := json.Marshal(snapshotHashMaterial{
		SchemaVersion: item.SchemaVersion,
		InvestigationID: item.InvestigationID,
		CaseID: item.CaseID,
		ManifestVersion: item.ManifestVersion,
		ManifestSHA256: item.ManifestSHA256,
		EvaluatorVersion: item.EvaluatorVersion,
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
