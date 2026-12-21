package goldenassessment

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/goldencase"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/investigation"
)

var (
	ErrUnavailable = errors.New("golden-case assessment repository is not configured")
	ErrInvalidInput = errors.New("invalid golden-case assessment input")
	ErrNotFound = errors.New("golden-case assessment resource not found")
	ErrRevisionConflict = errors.New("golden-case assessment revision conflict")
)

type Status string

const (
	StatusPass Status = "PASS"
	StatusFail Status = "FAIL"
	StatusUnknown Status = "UNKNOWN"
	StatusBlocked Status = "BLOCKED"
)

type EvidenceRelation string

const (
	RelationSupports EvidenceRelation = "SUPPORTS"
	RelationContradicts EvidenceRelation = "CONTRADICTS"
	RelationQualifies EvidenceRelation = "QUALIFIES"
	RelationContextualizes EvidenceRelation = "CONTEXTUALIZES"
	RelationDerivedFrom EvidenceRelation = "DERIVED_FROM"
)

type EvidenceLinkInput struct {
	EvidenceID string `json:"evidence_id"`
	RelationType EvidenceRelation `json:"relation_type"`
	Rationale string `json:"rationale"`
}

type EvidenceLink struct {
	AssessmentID string `json:"assessment_id"`
	EvidenceID string `json:"evidence_id"`
	RelationType EvidenceRelation `json:"relation_type"`
	Rationale string `json:"rationale"`
	EvidenceType string `json:"evidence_type"`
	SourceLocator []byte `json:"-"`
	SourceVersion string `json:"source_version,omitempty"`
	ContentHash string `json:"content_hash"`
	LifecycleStatus string `json:"lifecycle_status"`
	TaintLabels []string `json:"taint_labels"`
	CreatedAt string `json:"created_at"`
}

type Assessment struct {
	ID string `json:"id"`
	InvestigationID string `json:"investigation_id"`
	ProjectID string `json:"project_id"`
	CaseID string `json:"case_id"`
	CheckID string `json:"check_id"`
	RevisionNo int `json:"revision_no"`
	SupersedesAssessmentID string `json:"supersedes_assessment_id,omitempty"`
	Status Status `json:"status"`
	Rationale string `json:"rationale"`
	ActorSubject string `json:"actor_subject"`
	RequestID string `json:"request_id,omitempty"`
	CreatedAt string `json:"created_at"`
	Evidence []EvidenceLink `json:"evidence"`
}

type RecordInput struct {
	InvestigationID string
	CaseID string
	CheckID string
	Status Status
	Rationale string
	SupersedesAssessmentID string
	ActorSubject string
	RequestID string
	Evidence []EvidenceLinkInput
}

type Repository interface {
	Record(context.Context, RecordInput) (Assessment, error)
	ListLatest(context.Context, string, string) ([]Assessment, error)
}

type Service struct {
	repository Repository
	investigations *investigation.Service
	catalog *goldencase.Catalog
}

var uuidPattern = regexp.MustCompile(`^[a-fA-F0-9]{8}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{12}$`)

func NewService(repository Repository, investigations *investigation.Service, catalog *goldencase.Catalog) *Service {
	return &Service{repository: repository, investigations: investigations, catalog: catalog}
}

func (s *Service) Enabled() bool {
	return s != nil && s.repository != nil && s.investigations != nil && s.catalog != nil
}

func (s *Service) CaseIDs() []string {
	if !s.Enabled() { return []string{} }
	return s.catalog.IDs()
}

func (s *Service) Record(ctx context.Context, input RecordInput) (Assessment, error) {
	if !s.Enabled() { return Assessment{}, ErrUnavailable }
	input.InvestigationID = strings.TrimSpace(input.InvestigationID)
	input.CaseID = strings.TrimSpace(input.CaseID)
	input.CheckID = strings.TrimSpace(input.CheckID)
	input.Rationale = strings.TrimSpace(input.Rationale)
	input.ActorSubject = strings.TrimSpace(input.ActorSubject)
	input.RequestID = strings.TrimSpace(input.RequestID)
	input.SupersedesAssessmentID = strings.TrimSpace(input.SupersedesAssessmentID)
	input.Status = Status(strings.ToUpper(strings.TrimSpace(string(input.Status))))

	if !uuidPattern.MatchString(input.InvestigationID) ||
		!isUUIDOrEmpty(input.SupersedesAssessmentID) ||
		len(input.ActorSubject) < 1 || len(input.ActorSubject) > 256 ||
		strings.ContainsAny(input.ActorSubject, "\r\n\x00") ||
		len(input.RequestID) > 128 ||
		len(input.Rationale) < 10 || len(input.Rationale) > 2000 ||
		!validStatus(input.Status) || len(input.Evidence) > 25 {
		return Assessment{}, ErrInvalidInput
	}
	manifest, ok := s.catalog.Get(input.CaseID)
	if !ok { return Assessment{}, ErrNotFound }
	var required bool
	found := false
	for _, check := range manifest.RequiredChecks {
		if check.ID == input.CheckID {
			found, required = true, check.RequiresEvidence
			break
		}
	}
	if !found { return Assessment{}, ErrNotFound }
	item, err := s.investigations.GetByID(ctx, input.InvestigationID)
	if err != nil { return Assessment{}, err }

	seen := make(map[string]struct{}, len(input.Evidence))
	supporting := 0
	for i := range input.Evidence {
		link := &input.Evidence[i]
		link.EvidenceID = strings.TrimSpace(link.EvidenceID)
		link.RelationType = EvidenceRelation(strings.ToUpper(strings.TrimSpace(string(link.RelationType))))
		link.Rationale = strings.TrimSpace(link.Rationale)
		if !uuidPattern.MatchString(link.EvidenceID) || !validRelation(link.RelationType) ||
			len(link.Rationale) < 10 || len(link.Rationale) > 2000 {
			return Assessment{}, fmt.Errorf("%w: every evidence link needs a valid ID, relation and rationale", ErrInvalidInput)
		}
		if _, exists := seen[link.EvidenceID]; exists {
			return Assessment{}, fmt.Errorf("%w: duplicate evidence IDs are not allowed", ErrInvalidInput)
		}
		seen[link.EvidenceID] = struct{}{}
		if link.RelationType == RelationSupports { supporting++ }
	}
	if required && input.Status == StatusPass && len(input.Evidence) == 0 {
		return Assessment{}, fmt.Errorf("%w: PASS requires at least one linked evidence record", ErrInvalidInput)
	}
	if input.Status == StatusPass && supporting == 0 {
		return Assessment{}, fmt.Errorf("%w: PASS requires at least one SUPPORTS evidence relation", ErrInvalidInput)
	}
	if input.Status == StatusFail && len(input.Evidence) == 0 {
		return Assessment{}, fmt.Errorf("%w: FAIL requires evidence explaining the failed check", ErrInvalidInput)
	}
	if item.ID != input.InvestigationID {
		return Assessment{}, ErrNotFound
	}
	return s.repository.Record(ctx, input)
}

func (s *Service) ListLatest(ctx context.Context, investigationID, caseID string) ([]Assessment, error) {
	if !s.Enabled() { return nil, ErrUnavailable }
	investigationID = strings.TrimSpace(investigationID)
	caseID = strings.TrimSpace(caseID)
	if !uuidPattern.MatchString(investigationID) { return nil, ErrNotFound }
	if _, ok := s.catalog.Get(caseID); !ok { return nil, ErrNotFound }
	if _, err := s.investigations.GetByID(ctx, investigationID); err != nil { return nil, err }
	items, err := s.repository.ListLatest(ctx, investigationID, caseID)
	if err != nil { return nil, err }
	if items == nil { items = []Assessment{} }
	return items, nil
}

func validStatus(status Status) bool {
	switch status {
	case StatusPass, StatusFail, StatusUnknown, StatusBlocked:
		return true
	default:
		return false
	}
}

func validRelation(relation EvidenceRelation) bool {
	switch relation {
	case RelationSupports, RelationContradicts, RelationQualifies, RelationContextualizes, RelationDerivedFrom:
		return true
	default:
		return false
	}
}

func isUUIDOrEmpty(value string) bool {
	return value == "" || uuidPattern.MatchString(value)
}
