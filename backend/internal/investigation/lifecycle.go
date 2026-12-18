package investigation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

var (
	ErrLifecycleUnavailable = errors.New("investigation lifecycle repository is not configured")
	ErrHypothesisNotFound   = errors.New("hypothesis not found")
	ErrEvidenceNotFound     = errors.New("evidence not found")
	ErrInvalidTransition    = errors.New("invalid hypothesis status transition")
	ErrInsufficientEvidence = errors.New("hypothesis status requires discriminating evidence")
	ErrConflictingEvidence  = errors.New("hypothesis has active evidence in both directions")
	ErrHypothesisTestNotFound = errors.New("hypothesis test not found")
	ErrHypothesisTestConflict = errors.New("hypothesis test key already exists")
	ErrHypothesisTestAlreadyRecorded = errors.New("hypothesis test result is already recorded")
	ErrEvidenceNotActive = errors.New("evidence must be active to attach to a hypothesis test")
	ErrInvalidHypothesisTestTransition = errors.New("invalid hypothesis test result transition")
)

var hypothesisTestKeyPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}package investigation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

var (
	ErrLifecycleUnavailable = errors.New("investigation lifecycle repository is not configured")
	ErrHypothesisNotFound   = errors.New("hypothesis not found")
	ErrEvidenceNotFound     = errors.New("evidence not found")
	ErrInvalidTransition    = errors.New("invalid hypothesis status transition")
	ErrInsufficientEvidence = errors.New("hypothesis status requires discriminating evidence")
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


type HypothesisTestKind string
type HypothesisTestResultStatus string
type HypothesisTestEvidenceRelation string

const (
	HypothesisTestLogQuery HypothesisTestKind = "LOG_QUERY"
	HypothesisTestTraceCorrelation HypothesisTestKind = "TRACE_CORRELATION"
	HypothesisTestSourceInspection HypothesisTestKind = "SOURCE_INSPECTION"
	HypothesisTestStaticAnalysis HypothesisTestKind = "STATIC_ANALYSIS"
	HypothesisTestDeploymentCheck HypothesisTestKind = "DEPLOYMENT_CHECK"
	HypothesisTestReproduction HypothesisTestKind = "REPRODUCTION"
	HypothesisTestHumanReview HypothesisTestKind = "HUMAN_REVIEW"
	HypothesisTestOther HypothesisTestKind = "OTHER"

	HypothesisTestNotRun HypothesisTestResultStatus = "NOT_RUN"
	HypothesisTestPass HypothesisTestResultStatus = "PASS"
	HypothesisTestFail HypothesisTestResultStatus = "FAIL"
	HypothesisTestInconclusive HypothesisTestResultStatus = "INCONCLUSIVE"
	HypothesisTestBlocked HypothesisTestResultStatus = "BLOCKED"
	HypothesisTestStale HypothesisTestResultStatus = "STALE"

	HypothesisTestSupports HypothesisTestEvidenceRelation = "SUPPORTS"
	HypothesisTestContradicts HypothesisTestEvidenceRelation = "CONTRADICTS"
	HypothesisTestContextualizes HypothesisTestEvidenceRelation = "CONTEXTUALIZES"
	HypothesisTestObservedDuring HypothesisTestEvidenceRelation = "OBSERVED_DURING"
)

type HypothesisTest struct {
	ID string `json:"id"`
	HypothesisID string `json:"hypothesis_id"`
	ProjectID string `json:"project_id"`
	TestKey string `json:"test_key"`
	TestKind HypothesisTestKind `json:"test_kind"`
	Proposition string `json:"proposition"`
	ExpectedIfTrue string `json:"expected_if_true"`
	ExpectedIfFalse string `json:"expected_if_false"`
	ResultStatus HypothesisTestResultStatus `json:"result_status"`
	Method json.RawMessage `json:"method"`
	ResultNote string `json:"result_note,omitempty"`
	PerformedByType string `json:"performed_by_type"`
	PerformedAt string `json:"performed_at,omitempty"`
	CreatedAt string `json:"created_at"`
}

type HypothesisTestEvidence struct {
	TestID string `json:"test_id"`
	EvidenceID string `json:"evidence_id"`
	RelationType HypothesisTestEvidenceRelation `json:"relation_type"`
	Rationale string `json:"rationale"`
	EvidenceType string `json:"evidence_type"`
	ContentHash string `json:"content_hash"`
	LifecycleStatus string `json:"lifecycle_status"`
	TaintLabels []string `json:"taint_labels"`
	CreatedAt string `json:"created_at"`
}

type HypothesisTestDetail struct {
	HypothesisTest
	Evidence []HypothesisTestEvidence `json:"evidence"`
	EvidenceTruncated bool `json:"evidence_truncated"`
}

type CreateHypothesisTestInput struct {
	RequestID string
	TestKey string
	TestKind HypothesisTestKind
	Proposition string
	ExpectedIfTrue string
	ExpectedIfFalse string
	Method json.RawMessage
}

type RecordHypothesisTestResultInput struct {
	RequestID string
	ResultStatus HypothesisTestResultStatus
	ResultNote string
}

type AttachHypothesisTestEvidenceInput struct {
	RequestID string
	EvidenceID string
	RelationType HypothesisTestEvidenceRelation
	Rationale string
}

type HypothesisTestRepository interface {
	CreateHypothesisTest(ctx context.Context, investigationID, hypothesisID string, input CreateHypothesisTestInput) (HypothesisTest, error)
	RecordHypothesisTestResult(ctx context.Context, investigationID, hypothesisID, testID string, input RecordHypothesisTestResultInput) (HypothesisTest, error)
	AttachHypothesisTestEvidence(ctx context.Context, investigationID, hypothesisID, testID string, input AttachHypothesisTestEvidenceInput) (HypothesisTestEvidence, error)
	ListHypothesisTests(ctx context.Context, investigationID, hypothesisID string) ([]HypothesisTestDetail, error)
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


func (s *Service) HypothesisTestsEnabled() bool {
	if s == nil || s.repository == nil { return false }
	_, ok := s.repository.(HypothesisTestRepository)
	return ok
}

func (s *Service) hypothesisTestRepository() (HypothesisTestRepository, error) {
	if s == nil || s.repository == nil { return nil, ErrLifecycleUnavailable }
	repository, ok := s.repository.(HypothesisTestRepository)
	if !ok { return nil, ErrLifecycleUnavailable }
	return repository, nil
}

func (s *Service) CreateHypothesisTest(ctx context.Context, investigationID, hypothesisID string, input CreateHypothesisTestInput) (HypothesisTest, error) {
	repository, err := s.hypothesisTestRepository()
	if err != nil { return HypothesisTest{}, err }
	investigationID, hypothesisID = strings.TrimSpace(investigationID), strings.TrimSpace(hypothesisID)
	input.TestKey = strings.TrimSpace(input.TestKey)
	input.TestKind = HypothesisTestKind(strings.ToUpper(strings.TrimSpace(string(input.TestKind))))
	input.Proposition = strings.TrimSpace(input.Proposition)
	input.ExpectedIfTrue = strings.TrimSpace(input.ExpectedIfTrue)
	input.ExpectedIfFalse = strings.TrimSpace(input.ExpectedIfFalse)
	if !isUUID(investigationID) { return HypothesisTest{}, ErrNotFound }
	if !isUUID(hypothesisID) || !hypothesisTestKeyPattern.MatchString(input.TestKey) ||
		!validHypothesisTestKind(input.TestKind) ||
		len(input.Proposition) < 10 || len(input.Proposition) > 4000 ||
		len(input.ExpectedIfTrue) > 4000 || len(input.ExpectedIfFalse) > 4000 {
		return HypothesisTest{}, ErrInvalidInput
	}
	input.Method, err = normalizeHypothesisTestMethod(input.Method)
	if err != nil { return HypothesisTest{}, err }
	return repository.CreateHypothesisTest(ctx, investigationID, hypothesisID, input)
}

func (s *Service) RecordHypothesisTestResult(ctx context.Context, investigationID, hypothesisID, testID string, input RecordHypothesisTestResultInput) (HypothesisTest, error) {
	repository, err := s.hypothesisTestRepository()
	if err != nil { return HypothesisTest{}, err }
	investigationID, hypothesisID, testID = strings.TrimSpace(investigationID), strings.TrimSpace(hypothesisID), strings.TrimSpace(testID)
	input.ResultStatus = HypothesisTestResultStatus(strings.ToUpper(strings.TrimSpace(string(input.ResultStatus))))
	input.ResultNote = strings.TrimSpace(input.ResultNote)
	if !isUUID(investigationID) { return HypothesisTest{}, ErrNotFound }
	if !isUUID(hypothesisID) || !isUUID(testID) || !validRecordedTestResult(input.ResultStatus) ||
		len(input.ResultNote) < 10 || len(input.ResultNote) > 2000 {
		return HypothesisTest{}, ErrInvalidInput
	}
	return repository.RecordHypothesisTestResult(ctx, investigationID, hypothesisID, testID, input)
}

func (s *Service) AttachHypothesisTestEvidence(ctx context.Context, investigationID, hypothesisID, testID string, input AttachHypothesisTestEvidenceInput) (HypothesisTestEvidence, error) {
	repository, err := s.hypothesisTestRepository()
	if err != nil { return HypothesisTestEvidence{}, err }
	investigationID, hypothesisID, testID = strings.TrimSpace(investigationID), strings.TrimSpace(hypothesisID), strings.TrimSpace(testID)
	input.EvidenceID = strings.TrimSpace(input.EvidenceID)
	input.RelationType = HypothesisTestEvidenceRelation(strings.ToUpper(strings.TrimSpace(string(input.RelationType))))
	input.Rationale = strings.TrimSpace(input.Rationale)
	if !isUUID(investigationID) { return HypothesisTestEvidence{}, ErrNotFound }
	if !isUUID(hypothesisID) || !isUUID(testID) || !isUUID(input.EvidenceID) ||
		!validHypothesisTestEvidenceRelation(input.RelationType) ||
		len(input.Rationale) < 10 || len(input.Rationale) > 2000 {
		return HypothesisTestEvidence{}, ErrInvalidInput
	}
	return repository.AttachHypothesisTestEvidence(ctx, investigationID, hypothesisID, testID, input)
}

func (s *Service) ListHypothesisTests(ctx context.Context, investigationID, hypothesisID string) ([]HypothesisTestDetail, error) {
	repository, err := s.hypothesisTestRepository()
	if err != nil { return nil, err }
	investigationID, hypothesisID = strings.TrimSpace(investigationID), strings.TrimSpace(hypothesisID)
	if !isUUID(investigationID) { return nil, ErrNotFound }
	if !isUUID(hypothesisID) { return nil, ErrInvalidInput }
	items, err := repository.ListHypothesisTests(ctx, investigationID, hypothesisID)
	if err != nil { return nil, err }
	for i := range items {
		items[i].EvidenceTruncated = len(items[i].Evidence) > 200
		if items[i].EvidenceTruncated { items[i].Evidence = items[i].Evidence[:200] }
		if items[i].Evidence == nil { items[i].Evidence = []HypothesisTestEvidence{} }
	}
	return items, nil
}

func validHypothesisTestKind(value HypothesisTestKind) bool {
	switch value {
	case HypothesisTestLogQuery, HypothesisTestTraceCorrelation, HypothesisTestSourceInspection,
		HypothesisTestStaticAnalysis, HypothesisTestDeploymentCheck, HypothesisTestReproduction,
		HypothesisTestHumanReview, HypothesisTestOther:
		return true
	default: return false
	}
}

func validRecordedTestResult(value HypothesisTestResultStatus) bool {
	switch value {
	case HypothesisTestPass, HypothesisTestFail, HypothesisTestInconclusive,
		HypothesisTestBlocked, HypothesisTestStale:
		return true
	default: return false
	}
}

func validHypothesisTestEvidenceRelation(value HypothesisTestEvidenceRelation) bool {
	switch value {
	case HypothesisTestSupports, HypothesisTestContradicts,
		HypothesisTestContextualizes, HypothesisTestObservedDuring:
		return true
	default: return false
	}
}

func normalizeHypothesisTestMethod(raw json.RawMessage) (json.RawMessage, error) {
	if len(raw) == 0 { return json.RawMessage("{}"), nil }
	if len(raw) > 16<<10 { return nil, ErrInvalidInput }
	var value map[string]json.RawMessage
	if err := json.Unmarshal(raw, &value); err != nil || value == nil {
		return nil, fmt.Errorf("%w: method must be a JSON object", ErrInvalidInput)
	}
	canonical, err := json.Marshal(value)
	if err != nil { return nil, fmt.Errorf("%w: method must be a JSON object", ErrInvalidInput) }
	return canonical, nil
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
