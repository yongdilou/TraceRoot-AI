package investigation

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

var (
	ErrLifecycleUnavailable = errors.New("investigation lifecycle repository is not configured")
	ErrHypothesisNotFound   = errors.New("hypothesis not found")
	ErrEvidenceNotFound     = errors.New("evidence not found")
	ErrInvalidTransition    = errors.New("invalid hypothesis status transition")
	ErrInsufficientEvidence = errors.New("hypothesis status requires discriminating evidence")
	ErrConflictingEvidence  = errors.New("hypothesis has active evidence in both directions")
)

type HypothesisStatus string

const (
	HypothesisProposed      HypothesisStatus = "PROPOSED"
	HypothesisInvestigating HypothesisStatus = "INVESTIGATING"
	HypothesisSupported     HypothesisStatus = "SUPPORTED"
	HypothesisWeakened      HypothesisStatus = "WEAKENED"
	HypothesisRefuted       HypothesisStatus = "REFUTED"
	HypothesisInconclusive  HypothesisStatus = "INCONCLUSIVE"
)

type EvidenceRelation string

const (
	EvidenceSupports       EvidenceRelation = "SUPPORTS"
	EvidenceContradicts    EvidenceRelation = "CONTRADICTS"
	EvidenceQualifies      EvidenceRelation = "QUALIFIES"
	EvidenceContextualizes EvidenceRelation = "CONTEXTUALIZES"
	EvidenceDerivedFrom    EvidenceRelation = "DERIVED_FROM"
)

type Hypothesis struct {
	ID                      string           `json:"id"`
	InvestigationID         string           `json:"investigation_id"`
	ProjectID               string           `json:"project_id"`
	Statement               string           `json:"statement"`
	Status                  HypothesisStatus `json:"status"`
	ExpectedIfTrue          string           `json:"expected_if_true"`
	ExpectedIfFalse         string           `json:"expected_if_false"`
	FalsificationConditions []string         `json:"falsification_conditions"`
	AlternativeExplanations []string         `json:"alternative_explanations"`
	CreatedAt               string           `json:"created_at"`
}

type HypothesisEvidence struct {
	HypothesisID    string           `json:"hypothesis_id"`
	EvidenceID      string           `json:"evidence_id"`
	RelationType    EvidenceRelation `json:"relation_type"`
	Rationale       string           `json:"rationale"`
	AssessedByType  string           `json:"assessed_by_type"`
	AssessmentVersion string         `json:"assessment_version"`
	EvidenceType    string           `json:"evidence_type"`
	ContentHash     string           `json:"content_hash"`
	LifecycleStatus string           `json:"lifecycle_status"`
	TaintLabels     []string         `json:"taint_labels"`
	CreatedAt       string           `json:"created_at"`
}

type HypothesisDetail struct {
	Hypothesis
	Evidence []HypothesisEvidence `json:"evidence"`
	EvidenceTruncated bool `json:"evidence_truncated"`
}

type CreateHypothesisInput struct {
	RequestID               string
	Statement               string
	ExpectedIfTrue          string
	ExpectedIfFalse         string
	FalsificationConditions []string
	AlternativeExplanations []string
}

type AttachEvidenceInput struct {
	RequestID    string
	EvidenceID   string
	RelationType EvidenceRelation
	Rationale    string
}

type LifecycleRepository interface {
	Repository
	CreateHypothesis(ctx context.Context, investigationID string, input CreateHypothesisInput) (Hypothesis, error)
	AttachHypothesisEvidence(ctx context.Context, investigationID, hypothesisID string, input AttachEvidenceInput) (HypothesisEvidence, error)
	UpdateHypothesisStatus(ctx context.Context, investigationID, hypothesisID string, next HypothesisStatus, requestID string) (Hypothesis, error)
	ListHypotheses(ctx context.Context, investigationID string) ([]Hypothesis, error)
	ListHypothesisEvidence(ctx context.Context, investigationID, hypothesisID string) ([]HypothesisEvidence, error)
}

func (s *Service) LifecycleEnabled() bool {
	if s == nil || s.repository == nil {
		return false
	}
	_, ok := s.repository.(LifecycleRepository)
	return ok
}

func (s *Service) lifecycleRepository() (LifecycleRepository, error) {
	if s == nil || s.repository == nil {
		return nil, ErrLifecycleUnavailable
	}
	repository, ok := s.repository.(LifecycleRepository)
	if !ok {
		return nil, ErrLifecycleUnavailable
	}
	return repository, nil
}

func (s *Service) CreateHypothesis(ctx context.Context, investigationID string, input CreateHypothesisInput) (Hypothesis, error) {
	repository, err := s.lifecycleRepository()
	if err != nil {
		return Hypothesis{}, err
	}
	investigationID = strings.TrimSpace(investigationID)
	if !isUUID(investigationID) {
		return Hypothesis{}, ErrNotFound
	}
	input.Statement = strings.TrimSpace(input.Statement)
	input.ExpectedIfTrue = strings.TrimSpace(input.ExpectedIfTrue)
	input.ExpectedIfFalse = strings.TrimSpace(input.ExpectedIfFalse)
	if len(input.Statement) < 10 || len(input.Statement) > 4000 ||
		len(input.ExpectedIfTrue) > 4000 || len(input.ExpectedIfFalse) > 4000 {
		return Hypothesis{}, fmt.Errorf("%w: statement must contain 10-4000 characters and expected observations at most 4000", ErrInvalidInput)
	}
	input.FalsificationConditions, err = normalizeBoundedList(input.FalsificationConditions, 20, 1000)
	if err != nil {
		return Hypothesis{}, fmt.Errorf("%w: falsification_conditions: %v", ErrInvalidInput, err)
	}
	input.AlternativeExplanations, err = normalizeBoundedList(input.AlternativeExplanations, 20, 1000)
	if err != nil {
		return Hypothesis{}, fmt.Errorf("%w: alternative_explanations: %v", ErrInvalidInput, err)
	}
	return repository.CreateHypothesis(ctx, investigationID, input)
}

func (s *Service) AttachHypothesisEvidence(ctx context.Context, investigationID, hypothesisID string, input AttachEvidenceInput) (HypothesisEvidence, error) {
	repository, err := s.lifecycleRepository()
	if err != nil {
		return HypothesisEvidence{}, err
	}
	investigationID = strings.TrimSpace(investigationID)
	hypothesisID = strings.TrimSpace(hypothesisID)
	input.EvidenceID = strings.TrimSpace(input.EvidenceID)
	input.RelationType = EvidenceRelation(strings.ToUpper(strings.TrimSpace(string(input.RelationType))))
	input.Rationale = strings.TrimSpace(input.Rationale)
	if !isUUID(investigationID) {
		return HypothesisEvidence{}, ErrNotFound
	}
	if !isUUID(hypothesisID) || !isUUID(input.EvidenceID) ||
		!validEvidenceRelation(input.RelationType) || len(input.Rationale) > 2000 {
		return HypothesisEvidence{}, ErrInvalidInput
	}
	return repository.AttachHypothesisEvidence(ctx, investigationID, hypothesisID, input)
}

func (s *Service) UpdateHypothesisStatus(ctx context.Context, investigationID, hypothesisID, status, requestID string) (Hypothesis, error) {
	repository, err := s.lifecycleRepository()
	if err != nil {
		return Hypothesis{}, err
	}
	investigationID = strings.TrimSpace(investigationID)
	hypothesisID = strings.TrimSpace(hypothesisID)
	next := HypothesisStatus(strings.ToUpper(strings.TrimSpace(status)))
	if !isUUID(investigationID) {
		return Hypothesis{}, ErrNotFound
	}
	if !isUUID(hypothesisID) || !validHypothesisStatus(next) {
		return Hypothesis{}, ErrInvalidInput
	}
	return repository.UpdateHypothesisStatus(ctx, investigationID, hypothesisID, next, requestID)
}

func (s *Service) ListHypotheses(ctx context.Context, investigationID string) ([]HypothesisDetail, error) {
	repository, err := s.lifecycleRepository()
	if err != nil {
		return nil, err
	}
	investigationID = strings.TrimSpace(investigationID)
	if !isUUID(investigationID) {
		return nil, ErrNotFound
	}
	hypotheses, err := repository.ListHypotheses(ctx, investigationID)
	if err != nil {
		return nil, err
	}
	details := make([]HypothesisDetail, 0, len(hypotheses))
	for _, item := range hypotheses {
		evidence, listErr := repository.ListHypothesisEvidence(ctx, investigationID, item.ID)
		if listErr != nil {
			return nil, listErr
		}
		evidenceTruncated := len(evidence) > 200
		if evidenceTruncated { evidence = evidence[:200] }
		if evidence == nil { evidence = []HypothesisEvidence{} }
		details = append(details, HypothesisDetail{Hypothesis: item, Evidence: evidence, EvidenceTruncated: evidenceTruncated})
	}
	return details, nil
}

func CanTransitionHypothesisStatus(current, next HypothesisStatus) bool {
	allowed := map[HypothesisStatus]map[HypothesisStatus]bool{
		HypothesisProposed: {HypothesisInvestigating: true, HypothesisInconclusive: true},
		HypothesisInvestigating: {
			HypothesisSupported: true, HypothesisWeakened: true,
			HypothesisRefuted: true, HypothesisInconclusive: true,
		},
		HypothesisSupported: {
			HypothesisInvestigating: true, HypothesisWeakened: true, HypothesisRefuted: true,
		},
		HypothesisWeakened: {
			HypothesisInvestigating: true, HypothesisSupported: true,
			HypothesisRefuted: true, HypothesisInconclusive: true,
		},
		HypothesisRefuted: {HypothesisInvestigating: true},
		HypothesisInconclusive: {HypothesisInvestigating: true},
	}
	return allowed[current][next]
}

func validHypothesisStatus(value HypothesisStatus) bool {
	switch value {
	case HypothesisProposed, HypothesisInvestigating, HypothesisSupported,
		HypothesisWeakened, HypothesisRefuted, HypothesisInconclusive:
		return true
	default:
		return false
	}
}

func validEvidenceRelation(value EvidenceRelation) bool {
	switch value {
	case EvidenceSupports, EvidenceContradicts, EvidenceQualifies, EvidenceContextualizes, EvidenceDerivedFrom:
		return true
	default:
		return false
	}
}

func normalizeBoundedList(values []string, maxItems, maxLength int) ([]string, error) {
	if len(values) > maxItems {
		return nil, fmt.Errorf("at most %d items are allowed", maxItems)
	}
	result := make([]string, 0, len(values))
	seen := make(map[string]struct{}, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if len(value) > maxLength {
			return nil, fmt.Errorf("each item must be at most %d characters", maxLength)
		}
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result, nil
}

func ValidateHypothesisEvidenceForStatus(next HypothesisStatus, supporting, contradicting int) error {
	switch next {
	case HypothesisSupported:
		if supporting == 0 { return ErrInsufficientEvidence }
		if contradicting > 0 { return ErrConflictingEvidence }
	case HypothesisRefuted:
		if contradicting == 0 { return ErrInsufficientEvidence }
		if supporting > 0 { return ErrConflictingEvidence }
	case HypothesisWeakened:
		if contradicting == 0 { return ErrInsufficientEvidence }
	}
	return nil
}
