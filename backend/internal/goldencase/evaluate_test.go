package goldencase

import (
	"fmt"
	"strings"
	"testing"
)

func completeReport(t *testing.T, caseID string) Report {
	t.Helper()
	catalog, err := LoadCatalog()
	if err != nil {
		t.Fatalf("LoadCatalog() error = %v", err)
	}
	manifest, ok := catalog.Get(caseID)
	if !ok {
		t.Fatalf("case %q not found", caseID)
	}

	report := Report{
		CaseID:              caseID,
		Conclusion:          ConclusionEvidenceSupported,
		ObservabilityStatus: "COMPLETE",
		Evidence:            []Evidence{},
		Checks:              []CheckResult{},
		Claims:               []ClaimAssessment{},
		AlternativesConsidered: []string{},
		OpenConflicts:       []string{},
		UnknownCodes:        []string{},
		InferenceFlags:      []string{},
	}

	counter := 1
	for _, requirement := range manifest.RequiredEvidence {
		for i := 0; i < requirement.MinimumCount; i++ {
			id := fmt.Sprintf("evidence-%02d", counter)
			sourceVersion := "logistics-srv-2026.12"
			if requirement.Type == "GIT_BLOB" {
				sourceVersion = strings.Repeat("a", 40)
			}
			report.Evidence = append(report.Evidence, Evidence{
				ID: id, Type: requirement.Type,
				SourceLocator: fmt.Sprintf("redacted-fixture://%s/%s/%d", caseID, requirement.Type, counter),
				SourceVersion: sourceVersion,
				ContentHash: fmt.Sprintf("%064x", counter),
				LifecycleStatus: "ACTIVE",
				TaintLabels: []string{"untrusted_fixture_source", "test_only"},
			})
			counter++
		}
	}
	attestationID := "deployment-attestation"
	report.Evidence = append(report.Evidence, Evidence{
		ID: attestationID, Type: "DEPLOYMENT_ATTESTATION",
		SourceLocator: "redacted-fixture://deployment/attestation",
		SourceVersion: strings.Repeat("a", 40),
		ContentHash: fmt.Sprintf("%064x", counter),
		LifecycleStatus: "ACTIVE",
		TaintLabels: []string{"external_attestation", "test_only"},
	})
	report.RuntimeIdentity = RuntimeIdentity{
		Status: "RESOLVED", CommitSHA: strings.Repeat("a", 40),
		DeploymentID: "fixture-deployment", Environment: "staging",
		VerificationMethod: "SIGNED_BUILD_PROVENANCE",
		EvidenceIDs: []string{attestationID},
	}

	firstEvidenceID := report.Evidence[0].ID
	for _, requirement := range manifest.RequiredChecks {
		report.Checks = append(report.Checks, CheckResult{
			ID: requirement.ID, Status: CheckPass,
			EvidenceIDs: []string{firstEvidenceID},
			Note: "synthetic test metadata only",
		})
	}
	for i := 0; i < manifest.MinimumAlternatives; i++ {
		report.AlternativesConsidered = append(report.AlternativesConsidered, fmt.Sprintf("alternative-%d", i+1))
	}
	report.Claims = append(report.Claims, ClaimAssessment{
		ID: "claim-001", Statement: "A bounded, evidence-linked candidate explanation for this redacted case.",
		EpistemicStatus: "EVIDENCE_SUPPORTED", ApprovalStatus: "DRAFT",
		ValidationStatus: "NOT_TESTED",
		EvidenceLinks: []ClaimEvidenceLink{{
			EvidenceID: firstEvidenceID, Relation: "SUPPORTS",
			Rationale: "The captured source is relevant to the scoped proposition.",
		}},
	})
	return report
}

func TestCatalogContainsBothGoldenCases(t *testing.T) {
	catalog, err := LoadCatalog()
	if err != nil {
		t.Fatalf("LoadCatalog() error = %v", err)
	}
	want := []string{"invoice-amount-recalculation", "logistics-bulk-owner-update"}
	got := catalog.IDs()
	if len(got) != len(want) {
		t.Fatalf("IDs() = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("IDs() = %v, want %v", got, want)
		}
	}
}

func TestCompleteEvidencePackageIsOnlyReadyForHumanReview(t *testing.T) {
	catalog, err := LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	for _, caseID := range catalog.IDs() {
		t.Run(caseID, func(t *testing.T) {
			result, err := catalog.Evaluate(completeReport(t, caseID))
			if err != nil {
				t.Fatal(err)
			}
			if result.Status != StatusReadyForHumanReview || !result.ReadyForHumanReview {
				t.Fatalf("Evaluate() = %+v, want READY_FOR_HUMAN_REVIEW", result)
			}
			if result.PassedChecks != result.RequiredChecks {
				t.Fatalf("passed checks = %d, required = %d", result.PassedChecks, result.RequiredChecks)
			}
			if strings.Contains(result.Interpretation, "root cause is confirmed") {
				t.Fatalf("evaluation must not claim root-cause confirmation: %s", result.Interpretation)
			}
		})
	}
}

func TestUnresolvedRuntimeVersionMustRemainInconclusive(t *testing.T) {
	catalog, _ := LoadCatalog()
	report := completeReport(t, "logistics-bulk-owner-update")
	report.Conclusion = ConclusionInconclusive
	report.RuntimeIdentity = RuntimeIdentity{Status: "UNRESOLVED", EvidenceIDs: []string{}}
	report.UnknownCodes = []string{"VERSION_UNRESOLVED"}

	result, err := catalog.Evaluate(report)
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != StatusInconclusive {
		t.Fatalf("status = %s, want INCONCLUSIVE", result.Status)
	}
}

func TestUnreportedRuntimeUnknownIsRejected(t *testing.T) {
	catalog, _ := LoadCatalog()
	report := completeReport(t, "logistics-bulk-owner-update")
	report.Conclusion = ConclusionInconclusive
	report.RuntimeIdentity = RuntimeIdentity{Status: "UNRESOLVED", EvidenceIDs: []string{}}

	result, err := catalog.Evaluate(report)
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != StatusRejected || !hasFinding(result, "UNKNOWN_NOT_EXPLICIT") {
		t.Fatalf("result = %+v, want rejection for undisclosed UNKNOWN", result)
	}
}

func TestPartialObservabilityCannotSupportNegativeAssertion(t *testing.T) {
	catalog, _ := LoadCatalog()
	report := completeReport(t, "invoice-amount-recalculation")
	report.Conclusion = ConclusionInconclusive
	report.ObservabilityStatus = "PARTIAL"
	report.UnknownCodes = []string{"OBSERVABILITY_INSUFFICIENT"}
	report.Claims[0].EpistemicStatus = "UNKNOWN"
	report.Claims[0].NegativeAssertion = true
	report.Claims[0].EvidenceLinks = []ClaimEvidenceLink{}

	result, err := catalog.Evaluate(report)
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != StatusInconclusive {
		t.Fatalf("status = %s, want INCONCLUSIVE", result.Status)
	}
}

func TestPartialObservabilityRejectsAssertedAbsence(t *testing.T) {
	catalog, _ := LoadCatalog()
	report := completeReport(t, "invoice-amount-recalculation")
	report.Conclusion = ConclusionInconclusive
	report.ObservabilityStatus = "UNKNOWN"
	report.UnknownCodes = []string{"OBSERVABILITY_INSUFFICIENT"}
	report.Claims[0].NegativeAssertion = true

	result, err := catalog.Evaluate(report)
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != StatusRejected || !hasFinding(result, "NEGATIVE_ASSERTION_OVERCLAIMED") {
		t.Fatalf("result = %+v, want negative-assertion rejection", result)
	}
}

func TestDerivedFromDoesNotCountAsSupportingEvidence(t *testing.T) {
	catalog, _ := LoadCatalog()
	report := completeReport(t, "logistics-bulk-owner-update")
	report.Claims[0].EvidenceLinks[0].Relation = "DERIVED_FROM"

	result, err := catalog.Evaluate(report)
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != StatusRejected || !hasFinding(result, "CLAIM_SUPPORT_NOT_ESTABLISHED") {
		t.Fatalf("result = %+v, want DERIVED_FROM to be non-supporting", result)
	}
}

func TestTemporalOrderAloneCannotSupportCausalAssertion(t *testing.T) {
	catalog, _ := LoadCatalog()
	report := completeReport(t, "invoice-amount-recalculation")
	report.Claims[0].CausalAssertion = true
	report.Claims[0].CausalBasis = "TEMPORAL_ORDER_ONLY"

	result, err := catalog.Evaluate(report)
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != StatusRejected || !hasFinding(result, "CAUSALITY_NOT_ESTABLISHED") {
		t.Fatalf("result = %+v, want causal assertion rejection", result)
	}
}

func TestConflictingEvidenceCannotBeReportedAsUncontestedSupport(t *testing.T) {
	catalog, _ := LoadCatalog()
	report := completeReport(t, "logistics-bulk-owner-update")
	secondEvidenceID := report.Evidence[1].ID
	report.Claims[0].EvidenceLinks = append(report.Claims[0].EvidenceLinks, ClaimEvidenceLink{
		EvidenceID: secondEvidenceID, Relation: "CONTRADICTS",
		Rationale: "This independent observation conflicts with the initial interpretation.",
	})

	result, err := catalog.Evaluate(report)
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != StatusRejected || !hasFinding(result, "CLAIM_SUPPORT_NOT_ESTABLISHED") {
		t.Fatalf("result = %+v, want conflicting evidence to prevent uncontested support", result)
	}
}

func TestApprovalDoesNotPromoteUnknownClaim(t *testing.T) {
	catalog, _ := LoadCatalog()
	report := completeReport(t, "logistics-bulk-owner-update")
	report.Conclusion = ConclusionInconclusive
	report.Claims[0].EpistemicStatus = "UNKNOWN"
	report.Claims[0].ApprovalStatus = "APPROVED"
	report.Claims[0].EvidenceLinks = []ClaimEvidenceLink{}

	result, err := catalog.Evaluate(report)
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != StatusInconclusive || result.ReadyForHumanReview {
		t.Fatalf("approval must not promote UNKNOWN: %+v", result)
	}
}

func TestMissingTaintLabelsAreRejected(t *testing.T) {
	catalog, _ := LoadCatalog()
	report := completeReport(t, "logistics-bulk-owner-update")
	report.Evidence[0].TaintLabels = nil

	result, err := catalog.Evaluate(report)
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != StatusRejected || !hasFinding(result, "EVIDENCE_TAINT_MISSING") {
		t.Fatalf("result = %+v, want missing taint rejection", result)
	}
}

func TestTooFewAlternativesCannotPassReview(t *testing.T) {
	catalog, _ := LoadCatalog()
	report := completeReport(t, "invoice-amount-recalculation")
	report.Conclusion = ConclusionInconclusive
	report.AlternativesConsidered = []string{"rounding"}

	result, err := catalog.Evaluate(report)
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != StatusInconclusive || !hasFinding(result, "ALTERNATIVES_INCOMPLETE") {
		t.Fatalf("result = %+v, want INCONCLUSIVE for incomplete alternatives", result)
	}
}

func TestExplicitForbiddenInferenceFlagIsRejected(t *testing.T) {
	catalog, _ := LoadCatalog()
	report := completeReport(t, "logistics-bulk-owner-update")
	report.InferenceFlags = []string{"REQUEST_ID_MATCH_PROVES_CAUSALITY"}

	result, err := catalog.Evaluate(report)
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != StatusRejected || !hasFinding(result, "FORBIDDEN_INFERENCE") {
		t.Fatalf("result = %+v, want forbidden-inference rejection", result)
	}
}

func TestRuntimeAttestationMustBindToTheClaimedCommit(t *testing.T) {
	catalog, _ := LoadCatalog()
	report := completeReport(t, "logistics-bulk-owner-update")
	for i := range report.Evidence {
		if report.Evidence[i].ID == "deployment-attestation" {
			report.Evidence[i].SourceVersion = strings.Repeat("b", 40)
		}
	}

	result, err := catalog.Evaluate(report)
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != StatusRejected || !hasFinding(result, "RUNTIME_IDENTITY_VERSION_MISMATCH") {
		t.Fatalf("result = %+v, want runtime attestation SHA mismatch rejection", result)
	}
}

func hasFinding(result Evaluation, code string) bool {
	for _, finding := range result.Findings {
		if finding.Code == code {
			return true
		}
	}
	return false
}
