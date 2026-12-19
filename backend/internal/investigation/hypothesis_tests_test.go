package investigation

import (
	"context"
	"encoding/json"
	"testing"
)

const testHypothesisTestID = "d4d48888-122b-4c91-b2c5-7e4f2e7f4d44"

type hypothesisTestMemoryRepository struct {
	memoryInvestigationRepository
	createdInput CreateHypothesisTestInput
	recordInput RecordHypothesisTestResultInput
	evidenceInput AttachHypothesisTestEvidenceInput
	details []HypothesisTestDetail
}

func (m *hypothesisTestMemoryRepository) CreateHypothesisTest(_ context.Context, _, hypothesisID string, input CreateHypothesisTestInput) (HypothesisTest, error) {
	m.createdInput = input
	return HypothesisTest{
		ID: testHypothesisTestID,
		HypothesisID: hypothesisID,
		ProjectID: m.item.ProjectID,
		TestKey: input.TestKey,
		TestKind: input.TestKind,
		Proposition: input.Proposition,
		ResultStatus: HypothesisTestNotRun,
		Method: input.Method,
		PerformedByType: "ANONYMOUS",
	}, nil
}

func (m *hypothesisTestMemoryRepository) RecordHypothesisTestResult(_ context.Context, _, hypothesisID, testID string, input RecordHypothesisTestResultInput) (HypothesisTest, error) {
	m.recordInput = input
	return HypothesisTest{
		ID: testID, HypothesisID: hypothesisID,
		ResultStatus: input.ResultStatus, ResultNote: input.ResultNote,
		PerformedByType: "ANONYMOUS",
	}, nil
}

func (m *hypothesisTestMemoryRepository) AttachHypothesisTestEvidence(_ context.Context, _, _, testID string, input AttachHypothesisTestEvidenceInput) (HypothesisTestEvidence, error) {
	m.evidenceInput = input
	return HypothesisTestEvidence{
		TestID: testID, EvidenceID: input.EvidenceID,
		RelationType: input.RelationType, Rationale: input.Rationale,
		LifecycleStatus: "ACTIVE", TaintLabels: []string{"untrusted_repository_source"},
	}, nil
}

func (m *hypothesisTestMemoryRepository) ListHypothesisTests(context.Context, string, string) ([]HypothesisTestDetail, error) {
	return m.details, nil
}

func TestCreateHypothesisTestNormalizesAndBoundsDefinition(t *testing.T) {
	repo := &hypothesisTestMemoryRepository{}
	repo.item.ProjectID = "d9428888-122b-4c91-b2c5-7e4f2e7f4c11"
	service := NewService(repo)

	item, err := service.CreateHypothesisTest(context.Background(), testInvestigationID, testHypothesisID, CreateHypothesisTestInput{
		TestKey: " invoice.amount.static ",
		TestKind: "static_analysis",
		Proposition: "Inspect the exact branch that calculates the invoice total.",
		Method: json.RawMessage("{\"commit_sha\":\"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\",\"scope\":\"invoice\"}"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if item.ResultStatus != HypothesisTestNotRun || repo.createdInput.TestKind != HypothesisTestStaticAnalysis {
		t.Fatalf("unexpected test state or normalized kind: %#v %#v", item, repo.createdInput)
	}
	if string(repo.createdInput.Method) != "{\"commit_sha\":\"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\",\"scope\":\"invoice\"}" {
		t.Fatalf("method object was not normalized: %s", repo.createdInput.Method)
	}
}

func TestHypothesisTestServiceRejectsInvalidDefinitionsAndResults(t *testing.T) {
	service := NewService(&hypothesisTestMemoryRepository{})
	base := CreateHypothesisTestInput{
		TestKind: HypothesisTestStaticAnalysis,
		Proposition: "Inspect the static branch with enough explanation.",
	}
	base.TestKey = "invalid key"
	if _, err := service.CreateHypothesisTest(context.Background(), testInvestigationID, testHypothesisID, base); err == nil {
		t.Fatal("test key with spaces must be rejected")
	}
	base.TestKey = "valid.key"
	base.Method = json.RawMessage("[]")
	if _, err := service.CreateHypothesisTest(context.Background(), testInvestigationID, testHypothesisID, base); err == nil {
		t.Fatal("method must be a JSON object")
	}
	if _, err := service.RecordHypothesisTestResult(context.Background(), testInvestigationID, testHypothesisID, testHypothesisTestID,
		RecordHypothesisTestResultInput{ResultStatus: "NOT_RUN", ResultNote: "This is not a recorded outcome."}); err == nil {
		t.Fatal("NOT_RUN cannot be recorded as a result")
	}
	if _, err := service.RecordHypothesisTestResult(context.Background(), testInvestigationID, testHypothesisID, testHypothesisTestID,
		RecordHypothesisTestResultInput{ResultStatus: HypothesisTestPass, ResultNote: "short"}); err == nil {
		t.Fatal("a result requires an explanatory note")
	}
}

func TestRecordHypothesisTestResultAndAttachEvidenceNormalizeTypedFields(t *testing.T) {
	repo := &hypothesisTestMemoryRepository{}
	service := NewService(repo)

	result, err := service.RecordHypothesisTestResult(context.Background(), testInvestigationID, testHypothesisID, testHypothesisTestID,
		RecordHypothesisTestResultInput{ResultStatus: "pass", ResultNote: "The bounded source inspection found the expected branch."})
	if err != nil {
		t.Fatal(err)
	}
	if result.ResultStatus != HypothesisTestPass || repo.recordInput.ResultStatus != HypothesisTestPass {
		t.Fatalf("result status was not normalized: %#v", result)
	}

	evidence, err := service.AttachHypothesisTestEvidence(context.Background(), testInvestigationID, testHypothesisID, testHypothesisTestID,
		AttachHypothesisTestEvidenceInput{
			EvidenceID: testEvidenceID,
			RelationType: "observed_during",
			Rationale: "This source snapshot was inspected during the test execution.",
		})
	if err != nil {
		t.Fatal(err)
	}
	if evidence.RelationType != HypothesisTestObservedDuring || evidence.LifecycleStatus != "ACTIVE" {
		t.Fatalf("unexpected test evidence link: %#v", evidence)
	}
}
