package goldencase

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
)

var (
	sha256Pattern = regexp.MustCompile(`^[a-fA-F0-9]{64}$`)
	commitPattern = regexp.MustCompile(`^(?:[a-fA-F0-9]{40}|[a-fA-F0-9]{64})$`)
)

var acceptedRuntimeVerificationMethods = map[string]struct{}{
	"SIGNED_BUILD_PROVENANCE": {},
	"VERIFIED_BUILD_ID":       {},
	"VERIFIED_RUNTIME_REVISION": {},
}

var acceptedEpistemicStatuses = map[string]struct{}{
	"UNKNOWN": {}, "OBSERVED": {}, "INFERRED": {},
	"EVIDENCE_SUPPORTED": {}, "CONTESTED": {},
	"REFUTED": {}, "SUPERSEDED": {},
}

var acceptedApprovalStatuses = map[string]struct{}{
	"DRAFT": {}, "REVIEW_REQUIRED": {}, "APPROVED": {},
	"REJECTED": {}, "REVOKED": {}, "EXPIRED": {},
}

var acceptedValidationStatuses = map[string]struct{}{
	"NOT_TESTED": {}, "PASS": {}, "FAIL": {},
	"STALE_VALIDATION": {}, "BLOCKED": {},
}

var acceptedEvidenceRelations = map[string]struct{}{
	"SUPPORTS": {}, "CONTRADICTS": {}, "QUALIFIES": {},
	"CONTEXTUALIZES": {}, "DERIVED_FROM": {},
}

type evaluator struct {
	rejected     bool
	incomplete   bool
	findings     []Finding
	passedChecks int
}

func (c *Catalog) Evaluate(report Report) (Evaluation, error) {
	if c == nil {
		return Evaluation{}, fmt.Errorf("golden-case catalog is nil")
	}
	manifest, ok := c.Get(strings.TrimSpace(report.CaseID))
	if !ok {
		return Evaluation{}, fmt.Errorf("unknown golden-case ID %q", report.CaseID)
	}
	if report.Conclusion != ConclusionEvidenceSupported &&
		report.Conclusion != ConclusionInconclusive &&
		report.Conclusion != ConclusionBlocked {
		return Evaluation{}, fmt.Errorf("unsupported conclusion %q", report.Conclusion)
	}

	e := &evaluator{findings: make([]Finding, 0)}
	evidence := e.validateEvidence(report.Evidence)
	e.validateChecks(manifest, report.Checks, evidence)
	e.validateEvidenceRequirements(manifest, report.Evidence)
	e.validateRuntimeIdentity(manifest, report.RuntimeIdentity, evidence, report.UnknownCodes)
	e.validateObservability(report.ObservabilityStatus, report.UnknownCodes)
	e.validateConflicts(report.OpenConflicts, report.UnknownCodes)
	e.validateAlternatives(manifest, report.AlternativesConsidered)
	e.validateClaims(report.Claims, evidence, report.ObservabilityStatus)
	e.validateInferenceFlags(report.InferenceFlags)

	if report.Conclusion == ConclusionEvidenceSupported && e.incomplete {
		e.reject("CONCLUSION_OVERCLAIMED", "report claims evidence support while one or more required checks, source versions, conflicts or coverage states remain unresolved")
	}

	status := StatusReadyForHumanReview
	if e.incomplete || report.Conclusion != ConclusionEvidenceSupported {
		status = StatusInconclusive
	}
	if e.rejected {
		status = StatusRejected
	}
	sort.Slice(e.findings, func(i, j int) bool {
		if e.findings[i].Code == e.findings[j].Code {
			return e.findings[i].Message < e.findings[j].Message
		}
		return e.findings[i].Code < e.findings[j].Code
	})

	return Evaluation{
		SchemaVersion:       "traceroot.golden-case-evaluation.v1",
		CaseID:              manifest.ID,
		Status:              status,
		ReadyForHumanReview: status == StatusReadyForHumanReview,
		PassedChecks:        e.passedChecks,
		RequiredChecks:      len(manifest.RequiredChecks),
		Findings:            e.findings,
		GeneratedAt:         time.Now().UTC(),
		Interpretation:      "READY_FOR_HUMAN_REVIEW is a deterministic evidence-quality gate only. It does not confirm the root cause, validate business policy, authenticate a source, or replace independent human review.",
	}, nil
}

func (e *evaluator) validateEvidence(items []Evidence) map[string]Evidence {
	result := make(map[string]Evidence, len(items))
	for _, item := range items {
		if strings.TrimSpace(item.ID) == "" {
			e.reject("EVIDENCE_ID_MISSING", "an evidence record has no ID")
			continue
		}
		if _, exists := result[item.ID]; exists {
			e.reject("EVIDENCE_ID_DUPLICATE", "duplicate evidence ID "+item.ID)
			continue
		}
		result[item.ID] = item
		if !evidenceTypePattern.MatchString(item.Type) || strings.TrimSpace(item.SourceLocator) == "" {
			e.reject("EVIDENCE_PROVENANCE_INCOMPLETE", "evidence "+item.ID+" must include a typed source and source locator")
		}
		if !sha256Pattern.MatchString(item.ContentHash) {
			e.reject("EVIDENCE_HASH_INVALID", "evidence "+item.ID+" must include a 64-character SHA-256 content hash")
		}
		if item.LifecycleStatus != "ACTIVE" && item.LifecycleStatus != "REANCHORED" &&
			item.LifecycleStatus != "STALE" && item.LifecycleStatus != "EXPIRED" &&
			item.LifecycleStatus != "UNAVAILABLE" && item.LifecycleStatus != "INVALIDATED" {
			e.reject("EVIDENCE_LIFECYCLE_INVALID", "evidence "+item.ID+" has an unrecognized lifecycle status")
		}
		if len(item.TaintLabels) == 0 {
			e.reject("EVIDENCE_TAINT_MISSING", "evidence "+item.ID+" has no source-taint labels; provenance must not disappear during collection or transformation")
		}
	}
	return result
}

func (e *evaluator) validateChecks(manifest Manifest, checks []CheckResult, evidence map[string]Evidence) {
	byID := make(map[string]CheckResult, len(checks))
	for _, check := range checks {
		if strings.TrimSpace(check.ID) == "" {
			e.reject("CHECK_ID_MISSING", "an investigation check has no ID")
			continue
		}
		if _, exists := byID[check.ID]; exists {
			e.reject("CHECK_ID_DUPLICATE", "duplicate investigation check "+check.ID)
			continue
		}
		byID[check.ID] = check
		if check.Status != CheckPass && check.Status != CheckFail &&
			check.Status != CheckUnknown && check.Status != CheckBlocked {
			e.reject("CHECK_STATUS_INVALID", "check "+check.ID+" has an unsupported status")
		}
		for _, evidenceID := range check.EvidenceIDs {
			item, ok := evidence[evidenceID]
			if !ok {
				e.reject("CHECK_EVIDENCE_MISSING", "check "+check.ID+" references missing evidence "+evidenceID)
				continue
			}
			if item.LifecycleStatus != "ACTIVE" {
				e.reject("CHECK_EVIDENCE_INACTIVE", "check "+check.ID+" references non-active evidence "+evidenceID)
			}
		}
	}
	for _, requirement := range manifest.RequiredChecks {
		check, exists := byID[requirement.ID]
		if !exists {
			e.incompleteFinding("REQUIRED_CHECK_MISSING", "required check "+requirement.ID+" was not recorded")
			continue
		}
		switch check.Status {
		case CheckPass:
			if requirement.RequiresEvidence && len(check.EvidenceIDs) == 0 {
				e.reject("CHECK_PASS_WITHOUT_EVIDENCE", "check "+requirement.ID+" is marked PASS without linked evidence")
				continue
			}
			e.passedChecks++
		case CheckFail:
			e.reject("REQUIRED_CHECK_FAILED", "required check "+requirement.ID+" failed")
		case CheckUnknown:
			e.incompleteFinding("REQUIRED_CHECK_UNKNOWN", "required check "+requirement.ID+" remains UNKNOWN")
		case CheckBlocked:
			e.incompleteFinding("REQUIRED_CHECK_BLOCKED", "required check "+requirement.ID+" is BLOCKED")
		}
	}
}

func (e *evaluator) validateEvidenceRequirements(manifest Manifest, items []Evidence) {
	for _, requirement := range manifest.RequiredEvidence {
		count := 0
		for _, item := range items {
			if item.Type != requirement.Type || item.LifecycleStatus != "ACTIVE" ||
				!sha256Pattern.MatchString(item.ContentHash) || len(item.TaintLabels) == 0 {
				continue
			}
			if requirement.RequiresSourceVersion && strings.TrimSpace(item.SourceVersion) == "" {
				continue
			}
			if item.Type == "GIT_BLOB" && !commitPattern.MatchString(item.SourceVersion) {
				continue
			}
			count++
		}
		if count < requirement.MinimumCount {
			e.incompleteFinding("REQUIRED_EVIDENCE_MISSING",
				fmt.Sprintf("case requires at least %d ACTIVE %s evidence records with the required provenance; found %d", requirement.MinimumCount, requirement.Type, count))
		}
	}
}

func (e *evaluator) validateRuntimeIdentity(manifest Manifest, identity RuntimeIdentity, evidence map[string]Evidence, unknownCodes []string) {
	if !manifest.RequiresRuntimeIdentity {
		return
	}
	switch identity.Status {
	case "RESOLVED":
		if !commitPattern.MatchString(identity.CommitSHA) || strings.TrimSpace(identity.DeploymentID) == "" || strings.TrimSpace(identity.Environment) == "" {
			e.reject("RUNTIME_IDENTITY_INCOMPLETE", "RESOLVED runtime identity requires a full commit SHA and deployment ID")
			return
		}
		if _, ok := acceptedRuntimeVerificationMethods[identity.VerificationMethod]; !ok {
			e.reject("RUNTIME_IDENTITY_UNVERIFIED", "runtime identity requires signed build provenance, a verified build ID, or a verified runtime revision; manual declarations and unverified telemetry are insufficient")
			return
		}
		if len(identity.EvidenceIDs) == 0 {
			e.reject("RUNTIME_IDENTITY_EVIDENCE_MISSING", "resolved runtime identity must reference deployment/build provenance evidence")
			return
		}
		hasAttestation := false
		for _, id := range identity.EvidenceIDs {
			item, ok := evidence[id]
			if !ok || item.LifecycleStatus != "ACTIVE" {
				e.reject("RUNTIME_IDENTITY_EVIDENCE_INVALID", "runtime identity references missing or inactive evidence "+id)
				continue
			}
			if item.Type == "DEPLOYMENT_ATTESTATION" || item.Type == "BUILD_PROVENANCE" {
				if !strings.EqualFold(item.SourceVersion, identity.CommitSHA) {
					e.reject("RUNTIME_IDENTITY_VERSION_MISMATCH", "deployment/build provenance evidence "+id+" does not bind to the claimed runtime commit SHA")
				} else {
					hasAttestation = true
				}
			}
		}
		if !hasAttestation {
			e.reject("RUNTIME_IDENTITY_ATTESTATION_REQUIRED", "runtime identity requires an ACTIVE DEPLOYMENT_ATTESTATION or BUILD_PROVENANCE evidence record")
		}
	case "UNRESOLVED", "AMBIGUOUS":
		e.incompleteFinding("RUNTIME_VERSION_UNRESOLVED", "deployed source version is "+identity.Status+"; code findings must not be presented as production behavior")
		e.requireUnknownCode(unknownCodes, "VERSION_UNRESOLVED")
	default:
		e.reject("RUNTIME_IDENTITY_STATUS_INVALID", "runtime identity status must be RESOLVED, UNRESOLVED or AMBIGUOUS")
	}
}

func (e *evaluator) validateObservability(status string, unknownCodes []string) {
	switch status {
	case "COMPLETE":
		return
	case "PARTIAL", "UNKNOWN":
		e.incompleteFinding("OBSERVABILITY_INSUFFICIENT", "log sampling, retention or source coverage is incomplete or unknown; absence of an observation cannot prove absence of an event")
		e.requireUnknownCode(unknownCodes, "OBSERVABILITY_INSUFFICIENT")
	default:
		e.reject("OBSERVABILITY_STATUS_INVALID", "observability_status must be COMPLETE, PARTIAL or UNKNOWN")
	}
}

func (e *evaluator) validateConflicts(conflicts, unknownCodes []string) {
	if len(conflicts) == 0 {
		return
	}
	e.incompleteFinding("CONFLICT_UNRESOLVED", "one or more investigation conflicts remain open")
	e.requireUnknownCode(unknownCodes, "CONFLICT_UNRESOLVED")
}

func (e *evaluator) validateAlternatives(manifest Manifest, alternatives []string) {
	unique := make(map[string]struct{}, len(alternatives))
	for _, alternative := range alternatives {
		normalized := strings.ToLower(strings.TrimSpace(alternative))
		if normalized != "" {
			unique[normalized] = struct{}{}
		}
	}
	if len(unique) < manifest.MinimumAlternatives {
		e.incompleteFinding("ALTERNATIVES_INCOMPLETE",
			fmt.Sprintf("case requires at least %d distinct alternative explanations; found %d", manifest.MinimumAlternatives, len(unique)))
	}
}

func (e *evaluator) validateClaims(claims []ClaimAssessment, evidence map[string]Evidence, observability string) {
	if len(claims) == 0 {
		e.incompleteFinding("CLAIMS_MISSING", "no atomic claim or explicit UNKNOWN statement was included")
		return
	}
	seen := make(map[string]struct{}, len(claims))
	for _, claim := range claims {
		if strings.TrimSpace(claim.ID) == "" || strings.TrimSpace(claim.Statement) == "" {
			e.reject("CLAIM_INVALID", "each claim must have an ID and an atomic statement")
			continue
		}
		if _, exists := seen[claim.ID]; exists {
			e.reject("CLAIM_ID_DUPLICATE", "duplicate claim ID "+claim.ID)
			continue
		}
		seen[claim.ID] = struct{}{}
		if _, ok := acceptedEpistemicStatuses[claim.EpistemicStatus]; !ok {
			e.reject("CLAIM_EPISTEMIC_STATUS_INVALID", "claim "+claim.ID+" has an unsupported epistemic status")
			continue
		}
		if claim.ApprovalStatus != "" {
			if _, ok := acceptedApprovalStatuses[claim.ApprovalStatus]; !ok {
				e.reject("CLAIM_APPROVAL_STATUS_INVALID", "claim "+claim.ID+" has an unsupported approval status")
			}
		}
		if claim.ValidationStatus != "" {
			if _, ok := acceptedValidationStatuses[claim.ValidationStatus]; !ok {
				e.reject("CLAIM_VALIDATION_STATUS_INVALID", "claim "+claim.ID+" has an unsupported validation status")
			}
		}

		supporting, contradicting, contextual, linked := 0, 0, 0, 0
		for _, link := range claim.EvidenceLinks {
			if _, ok := acceptedEvidenceRelations[link.Relation]; !ok {
				e.reject("CLAIM_EVIDENCE_RELATION_INVALID", "claim "+claim.ID+" has an unsupported evidence relation")
				continue
			}
			item, ok := evidence[link.EvidenceID]
			if !ok {
				e.reject("CLAIM_EVIDENCE_MISSING", "claim "+claim.ID+" references missing evidence "+link.EvidenceID)
				continue
			}
			if item.LifecycleStatus != "ACTIVE" {
				e.reject("CLAIM_EVIDENCE_INACTIVE", "claim "+claim.ID+" references non-active evidence "+link.EvidenceID)
				continue
			}
			if strings.TrimSpace(link.Rationale) == "" {
				e.reject("CLAIM_EVIDENCE_RATIONALE_MISSING", "claim "+claim.ID+" has an evidence link without a rationale")
			}
			linked++
			switch link.Relation {
			case "SUPPORTS", "QUALIFIES":
				supporting++
			case "CONTRADICTS":
				contradicting++
			case "CONTEXTUALIZES":
				contextual++
			}
		}

		switch claim.EpistemicStatus {
		case "EVIDENCE_SUPPORTED":
			if supporting == 0 || contradicting > 0 {
				e.reject("CLAIM_SUPPORT_NOT_ESTABLISHED", "claim "+claim.ID+" is EVIDENCE_SUPPORTED but has no active SUPPORTS/QUALIFIES evidence or retains contradicting evidence")
			}
		case "OBSERVED":
			if supporting+contextual == 0 {
				e.reject("CLAIM_OBSERVATION_UNSOURCED", "claim "+claim.ID+" is OBSERVED without an active source evidence link")
			}
		case "REFUTED":
			if contradicting == 0 || supporting > 0 {
				e.reject("CLAIM_REFUTATION_NOT_ESTABLISHED", "claim "+claim.ID+" is REFUTED without contradicting evidence or still has supporting evidence")
			}
		case "CONTESTED":
			if supporting == 0 || contradicting == 0 {
				e.reject("CLAIM_CONTESTED_STATE_INCOMPLETE", "claim "+claim.ID+" is CONTESTED but does not retain both supporting and contradicting evidence")
			}
		case "INFERRED":
			if linked == 0 {
				e.reject("INFERENCE_UNSOURCED", "claim "+claim.ID+" is INFERRED without linked source evidence")
			}
		}

		if claim.NegativeAssertion && observability != "COMPLETE" && claim.EpistemicStatus != "UNKNOWN" {
			e.reject("NEGATIVE_ASSERTION_OVERCLAIMED", "claim "+claim.ID+" makes a negative assertion despite incomplete observability; preserve it as UNKNOWN")
		}
		if claim.CausalAssertion && claim.CausalBasis != "CONTROLLED_REPRODUCTION" && claim.CausalBasis != "INTERVENTION" {
			e.reject("CAUSALITY_NOT_ESTABLISHED", "claim "+claim.ID+" asserts causality without a controlled reproduction or intervention; temporal order and static call relationships alone are insufficient")
		}
	}
}

func (e *evaluator) validateInferenceFlags(flags []string) {
	for _, flag := range flags {
		flag = strings.TrimSpace(flag)
		if flag != "" {
			e.reject("FORBIDDEN_INFERENCE", "report contains forbidden inference flag "+flag)
		}
	}
}

func (e *evaluator) requireUnknownCode(codes []string, required string) {
	for _, code := range codes {
		if strings.EqualFold(strings.TrimSpace(code), required) {
			return
		}
	}
	e.reject("UNKNOWN_NOT_EXPLICIT", "required uncertainty code "+required+" was not included in the report")
}

func (e *evaluator) reject(code, message string) {
	e.rejected = true
	e.findings = append(e.findings, Finding{Code: code, Severity: "ERROR", Message: message})
}

func (e *evaluator) incompleteFinding(code, message string) {
	e.incomplete = true
	e.findings = append(e.findings, Finding{Code: code, Severity: "UNKNOWN", Message: message})
}
