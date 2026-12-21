package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strings"

	"github.com/gin-gonic/gin"

	claimapp "github.com/yongdilou/TraceRoot-AI/backend/internal/claim"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/goldencase"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/goldenassessment"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/investigation"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/investigationrunner"
)

const (
	goldenCaseClaimPageSize = 100
	goldenCaseMaxProjectClaims = 100
)

type goldenCasePreviewResponse struct {
	SchemaVersion  string                 `json:"schema_version"`
	Mode           string                 `json:"mode"`
	Case           goldencase.Manifest    `json:"case"`
	InvestigationID string                `json:"investigation_id"`
	ProjectID      string                 `json:"project_id"`
	InputSummary   goldenCaseInputSummary `json:"input_summary"`
	Warnings       []string               `json:"warnings"`
	Evaluation     goldencase.Evaluation  `json:"evaluation"`
	Limitations    []string               `json:"limitations"`
}

type goldenCaseInputSummary struct {
	EvidenceRecords          int `json:"evidence_records"`
	RelatedClaims             int `json:"related_claims"`
	OpenConflicts             int `json:"open_conflicts"`
	AlternativesFound         int `json:"alternatives_found"`
	RequiredChecks            int `json:"required_checks"`
	RecordedCheckAssessments  int `json:"recorded_check_assessments"`
}

func registerGoldenCaseEvaluationRoutes(
	api *gin.RouterGroup,
	service *investigation.Service,
	runner *investigationrunner.Service,
	claims *claimapp.Service,
	assessments *goldenassessment.Service,
) []string {
	if service == nil || !service.LifecycleEnabled() || !service.HypothesisTestsEnabled() {
		return nil
	}
	catalog, err := goldencase.LoadCatalog()
	if err != nil {
		return nil
	}

	api.GET("/investigations/:id/golden-case-evaluation", func(c *gin.Context) {
		caseID := strings.TrimSpace(c.Query("case_id"))
		if caseID == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{
				"code": "GOLDEN_CASE_ID_REQUIRED", "message": "case_id is required.",
			}})
			return
		}
		manifest, ok := catalog.Get(caseID)
		if !ok {
			c.JSON(http.StatusNotFound, gin.H{"error": gin.H{
				"code": "GOLDEN_CASE_NOT_FOUND", "message": "The requested golden-case manifest does not exist.",
			}})
			return
		}

		ctx := c.Request.Context()
		item, err := service.GetByID(ctx, c.Param("id"))
		if err != nil {
			writeInvestigationError(c, err)
			return
		}

		hypotheses, runs, warnings, err := loadGoldenCaseHypotheses(ctx, service, runner, item.ID)
		if err != nil {
			if errors.Is(err, investigation.ErrLifecycleUnavailable) {
				c.JSON(http.StatusServiceUnavailable, gin.H{"error": gin.H{
					"code": "INVESTIGATION_DOSSIER_NOT_READY", "message": "Investigation lifecycle data is not available.",
				}})
				return
			}
			writeInvestigationLifecycleError(c, err)
			return
		}
		evidenceManifest := buildDossierEvidenceManifest(hypotheses, runs)
		relatedClaims, claimsComplete, claimsAvailable, err := loadGoldenCaseClaims(ctx, claims, item.ProjectID, evidenceManifest)
		if err != nil {
			writeClaimError(c, err)
			return
		}
		var relatedConflicts []claimapp.Conflict
		conflictsComplete, conflictsAvailable := false, claimsAvailable
		if claimsAvailable {
			relatedConflicts, conflictsComplete, err = loadGoldenCaseConflicts(ctx, claims, item.ProjectID, relatedClaims)
			if err != nil {
				writeClaimError(c, err)
				return
			}
		}
		report := buildGoldenCaseReport(
			manifest, item, hypotheses, evidenceManifest,
			relatedClaims, relatedConflicts,
			claimsAvailable && claimsComplete,
		)
		if !claimsAvailable {
			warnings = append(warnings, "PROJECT_CLAIM_REGISTRY_UNAVAILABLE")
			report.UnknownCodes = append(report.UnknownCodes, "CLAIM_REGISTRY_UNAVAILABLE")
		} else if !claimsComplete {
			warnings = append(warnings, "PROJECT_CLAIM_LIST_TRUNCATED")
			report.UnknownCodes = append(report.UnknownCodes, "CLAIM_REGISTRY_TRUNCATED")
		}
		recordedAssessments := make([]goldenassessment.Assessment, 0)
		if assessments == nil || !assessments.Enabled() {
			warnings = append(warnings, "GOLDEN_CASE_ASSESSMENT_STORE_UNAVAILABLE")
			report.UnknownCodes = append(report.UnknownCodes, "CASE_CHECK_ASSESSMENT_STORE_UNAVAILABLE")
		} else {
			recordedAssessments, err = assessments.ListLatest(ctx, item.ID, caseID)
			if err != nil {
				writeGoldenCaseAssessmentError(c, err)
				return
			}
			applyGoldenCaseAssessments(&report, recordedAssessments)
		}
		if claimsAvailable && !conflictsComplete {
			warnings = append(warnings, "PROJECT_CONFLICT_LIST_TRUNCATED")
			report.UnknownCodes = append(report.UnknownCodes, "CONFLICT_REGISTRY_TRUNCATED")
		}
		if !conflictsAvailable {
			report.UnknownCodes = append(report.UnknownCodes, "CONFLICT_REGISTRY_UNAVAILABLE")
		}
		if len(evidenceManifest) > 0 {
			warnings = append(warnings,
				"DOSSIER_DOES_NOT_EXPOSE_SOURCE_LOCATORS_OR_SOURCE_VERSIONS",
				"EXISTING_EVIDENCE_METADATA_IS_NOT_A_SOURCE_AUTHENTICITY_ATTESTATION",
			)
		}
		evaluation, err := catalog.Evaluate(report)
		if err != nil {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": gin.H{
				"code": "GOLDEN_CASE_EVALUATION_INVALID", "message": "The derived investigation report could not be evaluated.",
			}})
			return
		}

		alternatives := make([]string, 0)
		for _, hypothesis := range hypotheses {
			alternatives = append(alternatives, hypothesis.AlternativeExplanations...)
		}
		c.Header("Cache-Control", "no-store")
		c.Header("X-Content-Type-Options", "nosniff")
		c.JSON(http.StatusOK, goldenCasePreviewResponse{
			SchemaVersion: "traceroot.golden-case-preview.v1",
			Mode: "READ_ONLY_DERIVED_PREVIEW",
			Case: manifest,
			InvestigationID: item.ID,
			ProjectID: item.ProjectID,
			InputSummary: goldenCaseInputSummary{
				EvidenceRecords: len(report.Evidence),
				RelatedClaims: len(relatedClaims),
				OpenConflicts: len(report.OpenConflicts),
				AlternativesFound: len(alternatives),
				RequiredChecks: len(manifest.RequiredChecks),
				RecordedCheckAssessments: len(recordedAssessments),
			},
			Warnings: uniqueSortedStrings(warnings),
			Evaluation: evaluation,
			Limitations: []string{
				"This endpoint derives a preview from existing TraceRoot records; it does not write an evaluation, mutate an investigation, or promote a Claim.",
				"Missing case-check assessments remain UNKNOWN. A hypothesis-test PASS is never silently converted into a golden-case check PASS.",
				"Investigation anchors are declarations, not verified runtime identity. Runtime identity remains UNRESOLVED until trusted build/deployment provenance is independently verified.",
				"Missing evidence source locators and source versions remain missing; the adapter never invents paths, commits, or hashes. Case-check assessment evidence reads the current evidence metadata at evaluation time.",
				"Observability coverage is not represented by the dossier and therefore remains UNKNOWN. No observation is not proof that an event did not occur.",
				"Claim assertion polarity and causality are not automatically inferred from prose; those classifications remain UNKNOWN.",
				"Assessment revisions are append-only and actor-attributed, but a PASS remains a reviewer-recorded check assessment rather than proof of root cause or business truth.",
				"READY_FOR_HUMAN_REVIEW, when eventually achieved, is only an evidence-quality gate and is not a root-cause verdict.",
			},
		})
	})
	return catalog.IDs()
}

func applyGoldenCaseAssessments(report *goldencase.Report, assessments []goldenassessment.Assessment) {
	if report == nil || len(assessments) == 0 {
		return
	}
	checkIndex := make(map[string]int, len(report.Checks))
	for index, check := range report.Checks {
		checkIndex[check.ID] = index
	}
	evidenceByID := make(map[string]goldencase.Evidence, len(report.Evidence))
	for _, item := range report.Evidence {
		evidenceByID[item.ID] = item
	}
	for _, assessment := range assessments {
		index, ok := checkIndex[assessment.CheckID]
		if !ok {
			// Service validation normally prevents this. Ignore stale or unknown
			// records defensively rather than appending unmanifested check IDs.
			continue
		}
		report.Checks[index].Status = goldencase.CheckStatus(assessment.Status)
		report.Checks[index].Note = assessment.Rationale
		report.Checks[index].EvidenceIDs = make([]string, 0, len(assessment.Evidence))
		for _, link := range assessment.Evidence {
			report.Checks[index].EvidenceIDs = append(report.Checks[index].EvidenceIDs, link.EvidenceID)
			locator := ""
			var locatorObject map[string]json.RawMessage
			if json.Unmarshal(link.SourceLocator, &locatorObject) == nil && len(locatorObject) > 0 {
				locator = string(link.SourceLocator)
			}
			evidenceByID[link.EvidenceID] = goldencase.Evidence{
				ID: link.EvidenceID,
				Type: link.EvidenceType,
				SourceLocator: locator,
				SourceVersion: link.SourceVersion,
				ContentHash: link.ContentHash,
				LifecycleStatus: link.LifecycleStatus,
				TaintLabels: append([]string(nil), link.TaintLabels...),
			}
		}
	}
	evidenceIDs := make([]string, 0, len(evidenceByID))
	for id := range evidenceByID {
		evidenceIDs = append(evidenceIDs, id)
	}
	sort.Strings(evidenceIDs)
	report.Evidence = make([]goldencase.Evidence, 0, len(evidenceIDs))
	for _, id := range evidenceIDs {
		report.Evidence = append(report.Evidence, evidenceByID[id])
	}
	reconcileCaseCheckUnknownCode(report)
}

func reconcileCaseCheckUnknownCode(report *goldencase.Report) {
	if report == nil { return }
	hasUnknown := false
	for _, check := range report.Checks {
		if check.Status == goldencase.CheckUnknown {
			hasUnknown = true
			break
		}
	}
	filtered := report.UnknownCodes[:0]
	for _, code := range report.UnknownCodes {
		if code != "CASE_CHECK_ASSESSMENT_NOT_RECORDED" {
			filtered = append(filtered, code)
		}
	}
	report.UnknownCodes = filtered
	if hasUnknown {
		report.UnknownCodes = append(report.UnknownCodes, "CASE_CHECK_ASSESSMENT_NOT_RECORDED")
	}
}

func loadGoldenCaseHypotheses(
	ctx context.Context,
	service *investigation.Service,
	runner *investigationrunner.Service,
	investigationID string,
) ([]dossierHypothesis, []dossierRun, []string, error) {
	details, err := service.ListHypotheses(ctx, investigationID)
	if err != nil {
		return nil, nil, nil, err
	}
	warnings := make([]string, 0)
	if len(details) > dossierMaxHypotheses {
		details = details[:dossierMaxHypotheses]
		warnings = append(warnings, "HYPOTHESIS_LIST_TRUNCATED")
	}
	hypotheses := make([]dossierHypothesis, 0, len(details))
	for _, detail := range details {
		tests, listErr := service.ListHypothesisTests(ctx, investigationID, detail.ID)
		if listErr != nil {
			return nil, nil, nil, listErr
		}
		testsTruncated := len(tests) > dossierMaxTestsPerHypothesis
		if testsTruncated {
			tests = tests[:dossierMaxTestsPerHypothesis]
			warnings = append(warnings, "HYPOTHESIS_TEST_LIST_TRUNCATED")
		}
		hypotheses = append(hypotheses, dossierHypothesis{
			Hypothesis: detail.Hypothesis,
			Evidence: detail.Evidence,
			EvidenceTruncated: detail.EvidenceTruncated,
			Tests: tests,
			TestsTruncated: testsTruncated,
		})
		if detail.EvidenceTruncated {
			warnings = append(warnings, "HYPOTHESIS_EVIDENCE_TRUNCATED")
		}
	}
	runs := make([]dossierRun, 0)
	if runner == nil || !runner.Enabled() {
		warnings = append(warnings, "INVESTIGATION_RUNNER_UNAVAILABLE")
	} else {
		steps, listErr := runner.ListSteps(ctx, investigationID, "", dossierMaxSteps)
		if listErr != nil {
			return nil, nil, nil, listErr
		}
		if len(steps) == dossierMaxSteps {
			warnings = append(warnings, "INVESTIGATION_STEP_LIST_MAY_BE_TRUNCATED")
		}
		runs = groupDossierSteps(steps)
	}
	return hypotheses, runs, warnings, nil
}

func loadGoldenCaseClaims(
	ctx context.Context,
	service *claimapp.Service,
	projectID string,
	evidenceManifest []dossierEvidence,
) ([]claimapp.Claim, bool, bool, error) {
	if service == nil || !service.Enabled() {
		return nil, false, false, nil
	}
	investigationEvidence := make(map[string]struct{}, len(evidenceManifest))
	for _, evidence := range evidenceManifest {
		investigationEvidence[evidence.EvidenceID] = struct{}{}
	}
	related := make([]claimapp.Claim, 0)
	complete := false
	for offset := 0; offset < goldenCaseMaxProjectClaims; offset += goldenCaseClaimPageSize {
		page, err := service.List(ctx, projectID, goldenCaseClaimPageSize, offset)
		if err != nil {
			return nil, false, true, err
		}
		for _, summary := range page {
			full, getErr := service.GetByID(ctx, summary.ID)
			if getErr != nil {
				return nil, false, true, getErr
			}
			isRelated := false
			for _, evidence := range full.Evidence {
				if _, ok := investigationEvidence[evidence.EvidenceID]; ok {
					isRelated = true
					break
				}
			}
			if isRelated {
				related = append(related, full)
			}
		}
		if len(page) < goldenCaseClaimPageSize {
			complete = true
			break
		}
	}
	return related, complete, true, nil
}

func loadGoldenCaseConflicts(
	ctx context.Context,
	service *claimapp.Service,
	projectID string,
	claims []claimapp.Claim,
) ([]claimapp.Conflict, bool, error) {
	if service == nil || !service.Enabled() {
		return nil, false, nil
	}
	relatedIDs := make(map[string]struct{}, len(claims))
	for _, claim := range claims {
		relatedIDs[claim.ID] = struct{}{}
	}
	if len(relatedIDs) == 0 {
		return []claimapp.Conflict{}, true, nil
	}
	related := make([]claimapp.Conflict, 0)
	complete := false
	for offset := 0; offset < goldenCaseMaxProjectClaims; offset += goldenCaseClaimPageSize {
		page, err := service.ListConflicts(ctx, projectID, goldenCaseClaimPageSize, offset)
		if err != nil {
			return nil, false, err
		}
		for _, conflict := range page {
			_, left := relatedIDs[conflict.LeftClaimID]
			_, right := relatedIDs[conflict.RightClaimID]
			if (left || right) && !strings.EqualFold(conflict.Status, "RESOLVED") {
				related = append(related, conflict)
			}
		}
		if len(page) < goldenCaseClaimPageSize {
			complete = true
			break
		}
	}
	return related, complete, nil
}

func buildGoldenCaseReport(
	manifest goldencase.Manifest,
	item investigation.Investigation,
	hypotheses []dossierHypothesis,
	dossierEvidence []dossierEvidence,
	claims []claimapp.Claim,
	conflicts []claimapp.Conflict,
	claimRegistryComplete bool,
) goldencase.Report {
	report := goldencase.Report{
		CaseID: manifest.ID,
		Conclusion: goldencase.ConclusionInconclusive,
		ObservabilityStatus: "UNKNOWN",
		Checks: make([]goldencase.CheckResult, 0, len(manifest.RequiredChecks)),
		Evidence: make([]goldencase.Evidence, 0),
		Claims: make([]goldencase.ClaimAssessment, 0, len(claims)),
		AlternativesConsidered: make([]string, 0),
		OpenConflicts: make([]string, 0),
		UnknownCodes: []string{
			"VERSION_UNRESOLVED",
			"OBSERVABILITY_INSUFFICIENT",
			"CASE_CHECK_ASSESSMENT_NOT_RECORDED",
			"CLAIM_ASSERTION_KIND_UNCLASSIFIED",
		},
	}
	for _, requirement := range manifest.RequiredChecks {
		report.Checks = append(report.Checks, goldencase.CheckResult{
			ID: requirement.ID,
			Status: goldencase.CheckUnknown,
			EvidenceIDs: []string{},
			Note: "No persisted case-check assessment exists. Hypothesis-test results and hypothesis status are not converted into a case-check PASS.",
		})
	}

	anchors := investigation.Anchors{}
	if len(item.InputAnchors) > 0 {
		_ = json.Unmarshal(item.InputAnchors, &anchors)
	}
	report.RuntimeIdentity = goldencase.RuntimeIdentity{
		Status: "UNRESOLVED",
		CommitSHA: anchors.CommitSHA,
		DeploymentID: anchors.DeploymentID,
		Environment: anchors.Environment,
		EvidenceIDs: []string{},
	}

	evidenceByID := make(map[string]goldencase.Evidence)
	for _, evidence := range dossierEvidence {
		evidenceByID[evidence.EvidenceID] = goldencase.Evidence{
			ID: evidence.EvidenceID,
			Type: evidence.EvidenceType,
			SourceLocator: "",
			ContentHash: evidence.ContentHash,
			LifecycleStatus: evidence.LifecycleStatus,
			TaintLabels: append([]string(nil), evidence.TaintLabels...),
		}
	}
	for _, claim := range claims {
		assessment := goldencase.ClaimAssessment{
			ID: claim.ID,
			Statement: claim.Statement,
			EpistemicStatus: string(claim.EpistemicStatus),
			ApprovalStatus: string(claim.ApprovalStatus),
			ValidationStatus: string(claim.ValidationStatus),
			EvidenceLinks: make([]goldencase.ClaimEvidenceLink, 0, len(claim.Evidence)),
		}
		for _, link := range claim.Evidence {
			assessment.EvidenceLinks = append(assessment.EvidenceLinks, goldencase.ClaimEvidenceLink{
				EvidenceID: link.EvidenceID,
				Relation: string(link.RelationType),
				Rationale: link.Rationale,
			})
			mergeGoldenCaseEvidence(evidenceByID, link.EvidenceID, link.EvidenceType, link.ContentHash, link.LifecycleStatus, link.TaintLabels)
		}
		report.Claims = append(report.Claims, assessment)
	}
	if len(report.Claims) == 0 && claimRegistryComplete {
		report.Claims = append(report.Claims, goldencase.ClaimAssessment{
			ID: "system-unknown-claim-linkage-" + item.ID,
			Statement: "No project Claim was found linked to evidence attached to this investigation in the completely enumerated Claim registry. This records missing linkage only; it does not assert that the business fact is absent.",
			EpistemicStatus: "UNKNOWN",
			EvidenceLinks: []goldencase.ClaimEvidenceLink{},
		})
	}

	evidenceIDs := make([]string, 0, len(evidenceByID))
	for id := range evidenceByID {
		evidenceIDs = append(evidenceIDs, id)
	}
	sort.Strings(evidenceIDs)
	for _, id := range evidenceIDs {
		report.Evidence = append(report.Evidence, evidenceByID[id])
	}
	for _, hypothesis := range hypotheses {
		report.AlternativesConsidered = append(report.AlternativesConsidered, hypothesis.AlternativeExplanations...)
	}
	for _, conflict := range conflicts {
		report.OpenConflicts = append(report.OpenConflicts, conflict.Type+": "+conflict.Description)
	}
	return report
}

func mergeGoldenCaseEvidence(
	evidenceByID map[string]goldencase.Evidence,
	id, evidenceType, contentHash, lifecycle string,
	taintLabels []string,
) {
	if strings.TrimSpace(id) == "" {
		return
	}
	item, exists := evidenceByID[id]
	if !exists {
		item = goldencase.Evidence{ID: id, TaintLabels: []string{}}
	}
	if item.Type == "" {
		item.Type = evidenceType
	}
	if item.ContentHash == "" {
		item.ContentHash = contentHash
	}
	if item.LifecycleStatus == "" {
		item.LifecycleStatus = lifecycle
	}
	for _, label := range taintLabels {
		found := false
		for _, current := range item.TaintLabels {
			if current == label {
				found = true
				break
			}
		}
		if !found && strings.TrimSpace(label) != "" {
			item.TaintLabels = append(item.TaintLabels, label)
		}
	}
	evidenceByID[id] = item
}

func uniqueSortedStrings(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}
