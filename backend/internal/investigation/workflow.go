package investigation

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

var (
	ErrInvalidHypothesis = errors.New("invalid investigation hypothesis")
	ErrInvalidTest = errors.New("invalid hypothesis test")
	ErrInvalidEvidenceRelation = errors.New("invalid hypothesis evidence relation")
	ErrEvidenceUnavailable = errors.New("evidence is unavailable in this project")
)

type HypothesisStatus string
const (
	HypothesisProposed HypothesisStatus = "PROPOSED"
	HypothesisInvestigating HypothesisStatus = "INVESTIGATING"
	HypothesisSupported HypothesisStatus = "SUPPORTED"
	HypothesisWeakened HypothesisStatus = "WEAKENED"
	HypothesisRefuted HypothesisStatus = "REFUTED"
	HypothesisInconclusive HypothesisStatus = "INCONCLUSIVE"
)
type TestStatus string
const (
	TestNotRun TestStatus = "NOT_RUN"
	TestPass TestStatus = "PASS"
	TestFail TestStatus = "FAIL"
	TestInconclusive TestStatus = "INCONCLUSIVE"
	TestBlocked TestStatus = "BLOCKED"
	TestStale TestStatus = "STALE"
)
type EvidenceRelationType string
const (
	EvidenceSupports EvidenceRelationType = "SUPPORTS"
	EvidenceContradicts EvidenceRelationType = "CONTRADICTS"
	EvidenceQualifies EvidenceRelationType = "QUALIFIES"
	EvidenceContextualizes EvidenceRelationType = "CONTEXTUALIZES"
	EvidenceDerivedFrom EvidenceRelationType = "DERIVED_FROM"
)

type Hypothesis struct {
	ID string `json:"id"`
	InvestigationID string `json:"investigation_id"`
	ProjectID string `json:"project_id"`
	Statement string `json:"statement"`
	Rationale string `json:"rationale"`
	ExpectedEvidence []string `json:"expected_evidence"`
	FalsificationConditions []string `json:"falsification_conditions"`
	Alternatives []string `json:"alternatives"`
	Status HypothesisStatus `json:"status"`
	Uncertainty string `json:"uncertainty"`
	NextAction string `json:"next_action"`
	CreatedByType string `json:"created_by_type"`
	CreatedBy string `json:"created_by"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}
type CreateHypothesisInput struct {
	InvestigationID string
	Statement string
	Rationale string
	ExpectedEvidence []string
	FalsificationConditions []string
	Alternatives []string
	Uncertainty string
	NextAction string
	CreatedByType string
	CreatedBy string
}
type HypothesisTest struct {
	ID string `json:"id"`
	HypothesisID string `json:"hypothesis_id"`
	ProjectID string `json:"project_id"`
	TestKey string `json:"test_key"`
	TestKind string `json:"test_kind"`
	Proposition string `json:"proposition"`
	ExpectedIfTrue string `json:"expected_if_true"`
	ExpectedIfFalse string `json:"expected_if_false"`
	ResultStatus TestStatus `json:"result_status"`
	ResultSummary string `json:"result_summary"`
	Method json.RawMessage `json:"method"`
	PerformedByType string `json:"performed_by_type"`
	PerformedBy string `json:"performed_by"`
	PerformedAt *time.Time `json:"performed_at,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}
type CreateTestInput struct {
	HypothesisID string
	TestKey string
	TestKind string
	Proposition string
	ExpectedIfTrue string
	ExpectedIfFalse string
	Method json.RawMessage
	PerformedByType string
	PerformedBy string
}
type HypothesisEvidence struct {
	HypothesisID string `json:"hypothesis_id"`
	EvidenceID string `json:"evidence_id"`
	ProjectID string `json:"project_id"`
	RelationType EvidenceRelationType `json:"relation_type"`
	Rationale string `json:"rationale"`
	AssessedByType string `json:"assessed_by_type"`
	AssessedBy string `json:"assessed_by"`
	AssessmentVersion string `json:"assessment_version"`
	EvidenceType string `json:"evidence_type"`
	SourceLocator json.RawMessage `json:"source_locator"`
	SourceVersion string `json:"source_version,omitempty"`
	ContentHash string `json:"content_hash"`
	LifecycleStatus string `json:"lifecycle_status"`
	TaintLabels json.RawMessage `json:"taint_labels"`
	CreatedAt time.Time `json:"created_at"`
}
type AttachEvidenceInput struct {
	HypothesisID string
	EvidenceID string
	RelationType EvidenceRelationType
	Rationale string
	AssessedByType string
	AssessedBy string
	AssessmentVersion string
}
type RecordTestResultInput struct {
	TestID string
	Status TestStatus
	Summary string
	EvidenceIDs []string
	PerformedByType string
	PerformedBy string
}

type WorkflowRepository interface {
	CreateHypothesis(context.Context, CreateHypothesisInput) (Hypothesis, error)
	ListHypotheses(context.Context, string) ([]Hypothesis, error)
	UpdateHypothesisStatus(context.Context, string, HypothesisStatus, string, string) (Hypothesis, error)
	CreateHypothesisTest(context.Context, CreateTestInput) (HypothesisTest, error)
	ListHypothesisTests(context.Context, string) ([]HypothesisTest, error)
	AttachHypothesisEvidence(context.Context, AttachEvidenceInput) (HypothesisEvidence, error)
	ListHypothesisEvidence(context.Context, string) ([]HypothesisEvidence, error)
	RecordHypothesisTestResult(context.Context, RecordTestResultInput) (HypothesisTest, error)
}

func (in CreateHypothesisInput) NormalizeAndValidate() (CreateHypothesisInput, error) {
	in.InvestigationID = strings.TrimSpace(in.InvestigationID)
	in.Statement = strings.TrimSpace(in.Statement)
	in.Rationale = strings.TrimSpace(in.Rationale)
	in.Uncertainty = strings.TrimSpace(in.Uncertainty)
	in.NextAction = strings.TrimSpace(in.NextAction)
	in.CreatedByType = strings.ToUpper(strings.TrimSpace(in.CreatedByType))
	in.CreatedBy = strings.TrimSpace(in.CreatedBy)
	if !isUUID(in.InvestigationID) || in.Statement == "" || len(in.Statement) > 4000 ||
		len(in.Rationale) > 8000 || len(in.Uncertainty) > 4000 || len(in.NextAction) > 2000 ||
		!validActorType(in.CreatedByType) || len(in.CreatedBy) > 200 {
		return in, ErrInvalidHypothesis
	}
	var err error
	if in.ExpectedEvidence, err = normalizeStringList(in.ExpectedEvidence, 20, 1000); err != nil { return in, err }
	if in.FalsificationConditions, err = normalizeStringList(in.FalsificationConditions, 20, 1000); err != nil { return in, err }
	if in.Alternatives, err = normalizeStringList(in.Alternatives, 20, 1000); err != nil { return in, err }
	return in, nil
}
func (in CreateTestInput) NormalizeAndValidate() (CreateTestInput, error) {
	in.HypothesisID = strings.TrimSpace(in.HypothesisID)
	in.TestKey = strings.TrimSpace(in.TestKey)
	in.TestKind = strings.ToUpper(strings.TrimSpace(in.TestKind))
	in.Proposition = strings.TrimSpace(in.Proposition)
	in.ExpectedIfTrue = strings.TrimSpace(in.ExpectedIfTrue)
	in.ExpectedIfFalse = strings.TrimSpace(in.ExpectedIfFalse)
	in.PerformedByType = strings.ToUpper(strings.TrimSpace(in.PerformedByType))
	in.PerformedBy = strings.TrimSpace(in.PerformedBy)
	if !isUUID(in.HypothesisID) || in.TestKey == "" || len(in.TestKey) > 128 ||
		!validTestKind(in.TestKind) || in.Proposition == "" || len(in.Proposition) > 4000 ||
		len(in.ExpectedIfTrue) > 2000 || len(in.ExpectedIfFalse) > 2000 ||
		!validActorType(in.PerformedByType) || len(in.PerformedBy) > 200 {
		return in, ErrInvalidTest
	}
	if len(in.Method) == 0 { in.Method = json.RawMessage("{}") }
	var obj map[string]any
	if err := json.Unmarshal(in.Method, &obj); err != nil || obj == nil || len(in.Method) > 16<<10 {
		return in, ErrInvalidTest
	}
	return in, nil
}
func (in AttachEvidenceInput) NormalizeAndValidate() (AttachEvidenceInput,error) {
	in.HypothesisID=strings.TrimSpace(in.HypothesisID);in.EvidenceID=strings.TrimSpace(in.EvidenceID)
	in.RelationType=EvidenceRelationType(strings.ToUpper(strings.TrimSpace(string(in.RelationType))))
	in.Rationale=strings.TrimSpace(in.Rationale);in.AssessedByType=strings.ToUpper(strings.TrimSpace(in.AssessedByType))
	in.AssessedBy=strings.TrimSpace(in.AssessedBy);in.AssessmentVersion=strings.TrimSpace(in.AssessmentVersion)
	if !isUUID(in.HypothesisID)||!isUUID(in.EvidenceID)||!validEvidenceRelation(in.RelationType)||
		len(in.Rationale)>4000||!validActorType(in.AssessedByType)||len(in.AssessedBy)>200||len(in.AssessmentVersion)>128{
		return in,ErrInvalidEvidenceRelation
	}
	return in,nil
}
func (in RecordTestResultInput) NormalizeAndValidate()(RecordTestResultInput,error){
	in.TestID=strings.TrimSpace(in.TestID);in.Summary=strings.TrimSpace(in.Summary)
	in.PerformedByType=strings.ToUpper(strings.TrimSpace(in.PerformedByType));in.PerformedBy=strings.TrimSpace(in.PerformedBy)
	if !isUUID(in.TestID)||!validRecordedTestStatus(in.Status)||in.Summary==""||len(in.Summary)>8000||
		!validActorType(in.PerformedByType)||len(in.PerformedBy)>200||len(in.EvidenceIDs)>20{
		return in,ErrInvalidTest
	}
	seen:=make(map[string]struct{},len(in.EvidenceIDs))
	for i,id:=range in.EvidenceIDs{
		id=strings.TrimSpace(id);if !isUUID(id){return in,ErrInvalidTest}
		if _,ok:=seen[id];ok{return in,ErrInvalidTest};seen[id]=struct{}{};in.EvidenceIDs[i]=id
	}
	return in,nil
}
func validActorType(v string)bool{switch v{case "HUMAN","AGENT","SYSTEM":return true;default:return false}}
func validTestKind(v string)bool{switch v{case "LOG_QUERY","TRACE_CORRELATION","SOURCE_INSPECTION","STATIC_ANALYSIS","DEPLOYMENT_CHECK","REPRODUCTION","HUMAN_REVIEW","OTHER":return true;default:return false}}
func validHypothesisStatus(v HypothesisStatus)bool{switch v{case HypothesisProposed,HypothesisInvestigating,HypothesisSupported,HypothesisWeakened,HypothesisRefuted,HypothesisInconclusive:return true;default:return false}}
func validEvidenceRelation(v EvidenceRelationType)bool{switch v{case EvidenceSupports,EvidenceContradicts,EvidenceQualifies,EvidenceContextualizes,EvidenceDerivedFrom:return true;default:return false}}
func validRecordedTestStatus(v TestStatus)bool{switch v{case TestPass,TestFail,TestInconclusive,TestBlocked,TestStale:return true;default:return false}}
func normalizeStringList(in []string,maxItems,maxLength int)([]string,error){
	if len(in)>maxItems{return nil,ErrInvalidHypothesis}
	out:=make([]string,0,len(in));for _,value:=range in{value=strings.TrimSpace(value);if value==""||len(value)>maxLength{return nil,ErrInvalidHypothesis};out=append(out,value)}
	return out,nil
}
