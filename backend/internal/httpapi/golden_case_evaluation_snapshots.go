package httpapi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	claimapp "github.com/yongdilou/TraceRoot-AI/backend/internal/claim"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/goldencase"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/goldenassessment"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/goldensnapshot"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/investigation"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/investigationrunner"
)

type createGoldenCaseSnapshotRequest struct {
	CaseID string `json:"case_id" binding:"required"`
}

type reevaluateGoldenCaseSnapshotRequest struct {
	Reason string `json:"reason" binding:"required"`
}

type goldenCaseSnapshotDerivation struct {
	response goldenCasePreviewResponse
	manifest goldencase.Manifest
	investigation investigation.Investigation
	report goldencase.Report
	assessments []goldenassessment.Assessment
	claims []claimapp.Claim
	conflicts []claimapp.Conflict
	warnings []string
}

type goldenCaseSnapshotDerivationError struct {
	kind string
	err error
}

func (e *goldenCaseSnapshotDerivationError) Error() string { return e.err.Error() }
func (e *goldenCaseSnapshotDerivationError) Unwrap() error { return e.err }

func registerGoldenCaseEvaluationSnapshotRoutes(
	api *gin.RouterGroup,
	service *investigation.Service,
	runner *investigationrunner.Service,
	claims *claimapp.Service,
	assessments *goldenassessment.Service,
	snapshots *goldensnapshot.Service,
) {
	if service == nil || !service.LifecycleEnabled() || !service.HypothesisTestsEnabled() ||
		snapshots == nil || !snapshots.Enabled() {
		return
	}
	catalog, err := goldencase.LoadCatalog()
	if err != nil { return }

	api.POST("/investigations/:id/golden-case-evaluation-snapshots", func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4<<10)
		var request createGoldenCaseSnapshotRequest
		if err := c.ShouldBindJSON(&request); err != nil || strings.TrimSpace(request.CaseID) == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{
				"code": "INVALID_GOLDEN_CASE_SNAPSHOT_REQUEST",
				"message": "A valid case_id is required.",
			}})
			return
		}
		captureStartedAt := time.Now().UTC()
		firstPass, err := deriveGoldenCaseSnapshot(c.Request.Context(), strings.TrimSpace(c.Param("id")), strings.TrimSpace(request.CaseID),
			service, runner, claims, assessments, catalog)
		if err != nil {
			writeGoldenCaseSnapshotDerivationError(c, err)
			return
		}
		verificationPassStartedAt := time.Now().UTC()
		verificationPass, err := deriveGoldenCaseSnapshot(c.Request.Context(), strings.TrimSpace(c.Param("id")), strings.TrimSpace(request.CaseID),
			service, runner, claims, assessments, catalog)
		verificationPassCompletedAt := time.Now().UTC()
		if err != nil {
			writeGoldenCaseSnapshotDerivationError(c, err)
			return
		}
		readSetSHA256, verificationReadSetSHA256, matched, err := verifyGoldenCaseSnapshotReadSets(firstPass, verificationPass)
		if err != nil {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": gin.H{
				"code": "GOLDEN_CASE_SNAPSHOT_READ_SET_ENCODING_FAILED",
				"message": "The source read set could not be fingerprinted safely.",
			}})
			return
		}
		if !matched {
			c.Header("Cache-Control", "no-store")
			c.JSON(http.StatusConflict, gin.H{"error": gin.H{
				"code": "GOLDEN_CASE_SNAPSHOT_SOURCE_CHANGED_DURING_CAPTURE",
				"message": "Source records changed between the two read passes. No snapshot was recorded; retry after the investigation data is stable.",
			}})
			return
		}
		derived := verificationPass
		inputSnapshot, assessmentRefs, evidenceRefs, err := buildGoldenCaseSnapshotInput(
			derived, captureStartedAt, verificationPassStartedAt, verificationPassCompletedAt,
			readSetSHA256, verificationReadSetSHA256)
		if err != nil {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": gin.H{
				"code": "GOLDEN_CASE_SNAPSHOT_ENCODING_FAILED",
				"message": "The derived evaluation inputs could not be encoded as a bounded snapshot.",
			}})
			return
		}
		evaluationSnapshot, err := json.Marshal(derived.response)
		if err != nil {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": gin.H{
				"code": "GOLDEN_CASE_SNAPSHOT_ENCODING_FAILED",
				"message": "The evaluation result could not be encoded as a snapshot.",
			}})
			return
		}
		manifestJSON, err := json.Marshal(derived.manifest)
		if err != nil {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": gin.H{
				"code": "GOLDEN_CASE_SNAPSHOT_ENCODING_FAILED",
				"message": "The manifest could not be encoded as a snapshot.",
			}})
			return
		}
		manifestHash := sha256.Sum256(manifestJSON)
		principal := CurrentPrincipal(c)
		item, err := snapshots.Create(c.Request.Context(), goldensnapshot.CreateInput{
			InvestigationID: derived.investigation.ID,
			CaseID: derived.manifest.ID,
			ManifestVersion: derived.manifest.SchemaVersion,
			ManifestSHA256: hex.EncodeToString(manifestHash[:]),
			EvaluatorVersion: goldensnapshot.EvaluatorVersion,
			InputSnapshot: inputSnapshot,
			EvaluationSnapshot: evaluationSnapshot,
			AssessmentRevisions: assessmentRefs,
			EvidenceFingerprints: evidenceRefs,
			ActorSubject: principal.Subject,
			RequestID: c.GetString("request_id"),
		})
		if err != nil {
			writeGoldenCaseSnapshotError(c, err)
			return
		}
		c.Header("Cache-Control", "no-store")
		c.Header("X-Content-Type-Options", "nosniff")
		c.JSON(http.StatusCreated, item)
	})

	api.GET("/investigations/:id/golden-case-evaluation-snapshots", func(c *gin.Context) {
		caseID := strings.TrimSpace(c.Query("case_id"))
		if _, ok := catalog.Get(caseID); caseID == "" || !ok {
			c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{
				"code": "GOLDEN_CASE_ID_REQUIRED_OR_INVALID",
				"message": "A valid manifest case_id is required.",
			}})
			return
		}
		limit := 20
		if raw := c.Query("limit"); raw != "" {
			parsed, parseErr := strconv.Atoi(raw)
			if parseErr != nil || parsed < 1 || parsed > 50 {
				c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{
					"code": "INVALID_GOLDEN_CASE_SNAPSHOT_LIMIT",
					"message": "limit must be an integer between 1 and 50.",
				}})
				return
			}
			limit = parsed
		}
		items, err := snapshots.ListLatest(c.Request.Context(), c.Param("id"), caseID, limit)
		if err != nil {
			writeGoldenCaseSnapshotError(c, err)
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, gin.H{"case_id": caseID, "items": items})
	})

	api.GET("/investigations/:id/golden-case-evaluation-snapshots/:snapshotID", func(c *gin.Context) {
		item, err := snapshots.GetByID(c.Request.Context(), c.Param("id"), c.Param("snapshotID"))
		if err != nil {
			writeGoldenCaseSnapshotError(c, err)
			return
		}
		c.Header("Cache-Control", "no-store")
		c.Header("X-Content-Type-Options", "nosniff")
		c.JSON(http.StatusOK, item)
	})

	if snapshots.ReevaluationEnabled() {
		api.POST("/investigations/:id/golden-case-evaluation-snapshots/:snapshotID/reevaluations", func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 8<<10)
		var request reevaluateGoldenCaseSnapshotRequest
		if err := c.ShouldBindJSON(&request); err != nil || len(strings.TrimSpace(request.Reason)) < 10 {
			c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{
				"code": "INVALID_GOLDEN_CASE_REEVALUATION_REQUEST",
				"message": "A re-evaluation reason between 10 and 2000 characters is required.",
			}})
			return
		}
		principal := CurrentPrincipal(c)
		item, err := snapshots.Reevaluate(c.Request.Context(), goldensnapshot.ReevaluateInput{
			InvestigationID: c.Param("id"),
			SnapshotID: c.Param("snapshotID"),
			Reason: request.Reason,
			ActorSubject: principal.Subject,
			RequestID: c.GetString("request_id"),
		})
		if err != nil {
			writeGoldenCaseSnapshotError(c, err)
			return
		}
		c.Header("Cache-Control", "no-store")
		c.Header("X-Content-Type-Options", "nosniff")
		c.JSON(http.StatusCreated, item)
	})

	api.GET("/investigations/:id/golden-case-evaluation-snapshots/:snapshotID/reevaluations", func(c *gin.Context) {
		limit := 20
		if raw := c.Query("limit"); raw != "" {
			parsed, parseErr := strconv.Atoi(raw)
			if parseErr != nil || parsed < 1 || parsed > 50 {
				c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{
					"code": "INVALID_GOLDEN_CASE_REEVALUATION_LIMIT",
					"message": "limit must be an integer between 1 and 50.",
				}})
				return
			}
			limit = parsed
		}
		items, err := snapshots.ListReevaluations(c.Request.Context(), c.Param("id"), c.Param("snapshotID"), limit)
		if err != nil {
			writeGoldenCaseSnapshotError(c, err)
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, gin.H{"snapshot_id": c.Param("snapshotID"), "items": items})
		})
	}
}

func deriveGoldenCaseSnapshot(
	ctx context.Context,
	investigationID, caseID string,
	service *investigation.Service,
	runner *investigationrunner.Service,
	claims *claimapp.Service,
	assessments *goldenassessment.Service,
	catalog *goldencase.Catalog,
) (goldenCaseSnapshotDerivation, error) {
	manifest, ok := catalog.Get(caseID)
	if !ok { return goldenCaseSnapshotDerivation{}, &goldenCaseSnapshotDerivationError{kind:"manifest", err:goldensnapshot.ErrNotFound} }
	item, err := service.GetByID(ctx, investigationID)
	if err != nil { return goldenCaseSnapshotDerivation{}, &goldenCaseSnapshotDerivationError{kind:"investigation", err:err} }

	hypotheses, runs, warnings, err := loadGoldenCaseHypotheses(ctx, service, runner, item.ID)
	if err != nil { return goldenCaseSnapshotDerivation{}, &goldenCaseSnapshotDerivationError{kind:"lifecycle", err:err} }
	evidenceManifest := buildDossierEvidenceManifest(hypotheses, runs)
	relatedClaims, claimsComplete, claimsAvailable, err := loadGoldenCaseClaims(ctx, claims, item.ProjectID, evidenceManifest)
	if err != nil { return goldenCaseSnapshotDerivation{}, &goldenCaseSnapshotDerivationError{kind:"claims", err:err} }
	var relatedConflicts []claimapp.Conflict
	conflictsComplete, conflictsAvailable := false, claimsAvailable
	if claimsAvailable {
		relatedConflicts, conflictsComplete, err = loadGoldenCaseConflicts(ctx, claims, item.ProjectID, relatedClaims)
		if err != nil { return goldenCaseSnapshotDerivation{}, &goldenCaseSnapshotDerivationError{kind:"claims", err:err} }
	}
	report := buildGoldenCaseReport(manifest, item, hypotheses, evidenceManifest,
		relatedClaims, relatedConflicts, claimsAvailable && claimsComplete)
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
		if err != nil { return goldenCaseSnapshotDerivation{}, &goldenCaseSnapshotDerivationError{kind:"assessments", err:err} }
		applyGoldenCaseAssessments(&report, recordedAssessments)
	}
	if claimsAvailable && !conflictsComplete {
		warnings = append(warnings, "PROJECT_CONFLICT_LIST_TRUNCATED")
		report.UnknownCodes = append(report.UnknownCodes, "CONFLICT_REGISTRY_TRUNCATED")
	}
	if !conflictsAvailable { report.UnknownCodes = append(report.UnknownCodes, "CONFLICT_REGISTRY_UNAVAILABLE") }
	if len(evidenceManifest) > 0 {
		warnings = append(warnings,
			"DOSSIER_DOES_NOT_EXPOSE_SOURCE_LOCATORS_OR_SOURCE_VERSIONS",
			"EXISTING_EVIDENCE_METADATA_IS_NOT_A_SOURCE_AUTHENTICITY_ATTESTATION")
	}
	evaluation, err := catalog.Evaluate(report)
	if err != nil { return goldenCaseSnapshotDerivation{}, &goldenCaseSnapshotDerivationError{kind:"evaluation", err:err} }
	alternatives := make([]string, 0)
	for _, hypothesis := range hypotheses { alternatives = append(alternatives, hypothesis.AlternativeExplanations...) }
	response := goldenCasePreviewResponse{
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
			"Snapshot inputs are assembled from read operations, not from one cross-service repeatable-read transaction. The snapshot exactly records the material observed by this request but does not claim a globally atomic database point-in-time.",
			"Missing case-check assessments remain UNKNOWN. A hypothesis-test PASS is never silently converted into a case-check PASS.",
			"Investigation anchors are declarations, not verified runtime identity. Runtime identity remains UNRESOLVED until trusted build/deployment provenance is independently verified.",
			"Missing evidence source locators and source versions remain missing; the adapter never invents paths, commits, or hashes. Case-check assessment evidence reads current evidence metadata during derivation.",
			"Observability coverage is not represented by the dossier and therefore remains UNKNOWN. No observation is not proof that an event did not occur.",
			"Claim assertion polarity and causality are not automatically inferred from prose; those classifications remain UNKNOWN.",
			"A PASS remains a reviewer-recorded check assessment rather than proof of root cause or business truth.",
			"READY_FOR_HUMAN_REVIEW is only an evidence-quality gate and is not a root-cause verdict.",
		},
	}
	return goldenCaseSnapshotDerivation{
		response: response, manifest: manifest, investigation: item, report: report,
		assessments: recordedAssessments, claims: relatedClaims, conflicts: relatedConflicts,
		warnings: uniqueSortedStrings(warnings),
	}, nil
}

func goldenCaseSnapshotReadSetSHA256(derived goldenCaseSnapshotDerivation) (string, error) {
	assessments := append([]goldenassessment.Assessment{}, derived.assessments...)
	sort.Slice(assessments, func(i, j int) bool { return assessments[i].ID < assessments[j].ID })
	claims := append([]claimapp.Claim{}, derived.claims...)
	sort.Slice(claims, func(i, j int) bool { return claims[i].ID < claims[j].ID })
	conflicts := append([]claimapp.Conflict{}, derived.conflicts...)
	sort.Slice(conflicts, func(i, j int) bool { return conflicts[i].ID < conflicts[j].ID })
	warnings := append([]string{}, derived.warnings...)
	sort.Strings(warnings)
	material := struct {
		Investigation investigation.Investigation `json:"investigation"`
		Manifest goldencase.Manifest `json:"manifest"`
		Report goldencase.Report `json:"report"`
		Assessments []goldenassessment.Assessment `json:"assessments"`
		Claims []claimapp.Claim `json:"claims"`
		Conflicts []claimapp.Conflict `json:"conflicts"`
		Warnings []string `json:"warnings"`
	}{
		Investigation: derived.investigation,
		Manifest: derived.manifest,
		Report: derived.report,
		Assessments: assessments,
		Claims: claims,
		Conflicts: conflicts,
		Warnings: warnings,
	}
	encoded, err := json.Marshal(material)
	if err != nil { return "", err }
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:]), nil
}

func verifyGoldenCaseSnapshotReadSets(first, second goldenCaseSnapshotDerivation) (string, string, bool, error) {
	firstDigest, err := goldenCaseSnapshotReadSetSHA256(first)
	if err != nil { return "", "", false, err }
	secondDigest, err := goldenCaseSnapshotReadSetSHA256(second)
	if err != nil { return "", "", false, err }
	return firstDigest, secondDigest, firstDigest == secondDigest, nil
}

func buildGoldenCaseSnapshotInput(
	derived goldenCaseSnapshotDerivation,
	captureStartedAt, verificationPassStartedAt, verificationPassCompletedAt time.Time,
	readSetSHA256, verificationReadSetSHA256 string,
) (json.RawMessage, []goldensnapshot.AssessmentRevision, []goldensnapshot.EvidenceFingerprint, error) {
	assessmentRefs := make([]goldensnapshot.AssessmentRevision, 0, len(derived.assessments))
	for _, item := range derived.assessments {
		assessmentRefs = append(assessmentRefs, goldensnapshot.AssessmentRevision{
			AssessmentID: item.ID, CaseID: item.CaseID, CheckID: item.CheckID,
			RevisionNo: item.RevisionNo, Status: string(item.Status),
		})
	}
	evidenceRefs := make([]goldensnapshot.EvidenceFingerprint, 0, len(derived.report.Evidence))
	for _, item := range derived.report.Evidence {
		evidenceRefs = append(evidenceRefs, goldensnapshot.EvidenceFingerprint{
			EvidenceID: item.ID, EvidenceType: item.Type, ContentHash: item.ContentHash,
			SourceVersion: item.SourceVersion, LifecycleStatus: item.LifecycleStatus,
			TaintLabels: append([]string(nil), item.TaintLabels...),
		})
	}
	type claimReference struct { ClaimID string `json:"claim_id"`; Revision int `json:"revision"` }
	type conflictReference struct { ConflictID string `json:"conflict_id"`; Status string `json:"status"` }
	captureCompletedAt := verificationPassCompletedAt
	if captureStartedAt.IsZero() || verificationPassStartedAt.Before(captureStartedAt) ||
		verificationPassCompletedAt.Before(verificationPassStartedAt) ||
		captureCompletedAt.Before(captureStartedAt) || readSetSHA256 == "" ||
		verificationReadSetSHA256 == "" || readSetSHA256 != verificationReadSetSHA256 ||
		len(readSetSHA256) != 64 {
		return nil, nil, nil, goldensnapshot.ErrInvalidInput
	}
	if _, err := hex.DecodeString(readSetSHA256); err != nil {
		return nil, nil, nil, goldensnapshot.ErrInvalidInput
	}
	claimRefs := make([]claimReference, 0, len(derived.claims))
	for _, item := range derived.claims { claimRefs = append(claimRefs, claimReference{ClaimID:item.ID, Revision:item.Revision}) }
	sort.Slice(claimRefs, func(i,j int) bool { return claimRefs[i].ClaimID < claimRefs[j].ClaimID })
	conflictRefs := make([]conflictReference, 0, len(derived.conflicts))
	for _, item := range derived.conflicts { conflictRefs = append(conflictRefs, conflictReference{ConflictID:item.ID, Status:item.Status}) }
	sort.Slice(conflictRefs, func(i,j int) bool { return conflictRefs[i].ConflictID < conflictRefs[j].ConflictID })

	input := struct {
		SchemaVersion string `json:"schema_version"`
		CaptureStartedAt time.Time `json:"capture_started_at"`
		CaptureCompletedAt time.Time `json:"capture_completed_at"`
		VerificationPassStartedAt time.Time `json:"verification_pass_started_at"`
		VerificationPassCompletedAt time.Time `json:"verification_pass_completed_at"`
		ConsistencyModel string `json:"consistency_model"`
		ConsistencyStatus string `json:"consistency_status"`
		ReadSetSHA256 string `json:"read_set_sha256"`
		VerificationReadSetSHA256 string `json:"verification_read_set_sha256"`
		Investigation investigation.Investigation `json:"investigation"`
		Manifest goldencase.Manifest `json:"manifest"`
		Report goldencase.Report `json:"report"`
		Warnings []string `json:"warnings"`
		AssessmentRevisions []goldensnapshot.AssessmentRevision `json:"assessment_revisions"`
		EvidenceFingerprints []goldensnapshot.EvidenceFingerprint `json:"evidence_fingerprints"`
		ClaimRevisions []claimReference `json:"claim_revisions"`
		ConflictReferences []conflictReference `json:"conflict_references"`
	}{
		SchemaVersion: goldensnapshot.SnapshotInputSchemaVersion,
		CaptureStartedAt: captureStartedAt,
		CaptureCompletedAt: captureCompletedAt,
		VerificationPassStartedAt: verificationPassStartedAt,
		VerificationPassCompletedAt: verificationPassCompletedAt,
		ConsistencyModel: goldensnapshot.SnapshotConsistencyModelDoubleCollect,
		ConsistencyStatus: goldensnapshot.SnapshotConsistencyStatusMatchedTwoPasses,
		ReadSetSHA256: readSetSHA256,
		VerificationReadSetSHA256: verificationReadSetSHA256,
		Investigation: derived.investigation,
		Manifest: derived.manifest,
		Report: derived.report,
		Warnings: derived.warnings,
		AssessmentRevisions: assessmentRefs,
		EvidenceFingerprints: evidenceRefs,
		ClaimRevisions: claimRefs,
		ConflictReferences: conflictRefs,
	}
	encoded, err := json.Marshal(input)
	if err != nil { return nil, nil, nil, err }
	if len(encoded) > 8<<20 { return nil, nil, nil, goldensnapshot.ErrInvalidInput }
	return json.RawMessage(encoded), assessmentRefs, evidenceRefs, nil
}

func writeGoldenCaseSnapshotDerivationError(c *gin.Context, err error) {
	var failure *goldenCaseSnapshotDerivationError
	if errors.As(err, &failure) {
		switch failure.kind {
		case "manifest":
			writeGoldenCaseSnapshotError(c, failure.err)
		case "investigation":
			writeInvestigationError(c, failure.err)
		case "lifecycle":
			writeInvestigationLifecycleError(c, failure.err)
		case "claims":
			writeClaimError(c, failure.err)
		case "assessments":
			writeGoldenCaseAssessmentError(c, failure.err)
		case "evaluation":
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": gin.H{
				"code": "GOLDEN_CASE_EVALUATION_INVALID",
				"message": "The derived investigation report could not be evaluated.",
			}})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"code":"GOLDEN_CASE_SNAPSHOT_FAILED","message":"The evaluation snapshot could not be derived."}})
		}
		return
	}
	c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{
		"code": "GOLDEN_CASE_SNAPSHOT_FAILED",
		"message": "The evaluation snapshot could not be derived.",
	}})
}

func writeGoldenCaseSnapshotError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, goldensnapshot.ErrUnavailable):
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": gin.H{
			"code": "GOLDEN_CASE_SNAPSHOT_NOT_READY", "message": "The snapshot store is not configured.",
		}})
	case errors.Is(err, goldensnapshot.ErrNotFound), errors.Is(err, investigation.ErrNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": gin.H{
			"code": "GOLDEN_CASE_SNAPSHOT_NOT_FOUND", "message": "The investigation, manifest or snapshot was not found.",
		}})
	case errors.Is(err, goldensnapshot.ErrInvalidInput):
		c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{
			"code": "INVALID_GOLDEN_CASE_SNAPSHOT", "message": "The snapshot payload exceeded its schema or size constraints.",
		}})
	case errors.Is(err, goldensnapshot.ErrSnapshotIntegrity):
		c.JSON(http.StatusConflict, gin.H{"error": gin.H{
			"code": "GOLDEN_CASE_SNAPSHOT_INTEGRITY_FAILED", "message": "The source snapshot did not pass integrity verification.",
		}})
	case errors.Is(err, goldensnapshot.ErrEvaluatorIdentityUnavailable):
		c.JSON(http.StatusConflict, gin.H{"error": gin.H{
			"code": "GOLDEN_CASE_EVALUATOR_IDENTITY_UNAVAILABLE", "message": "The source snapshot has no evaluator contract identity, or its registered contract is unavailable.",
		}})
	case errors.Is(err, goldensnapshot.ErrEvaluatorUnavailable):
		c.JSON(http.StatusConflict, gin.H{"error": gin.H{
			"code": "GOLDEN_CASE_EVALUATOR_VERSION_OR_CONTRACT_UNAVAILABLE", "message": "The evaluator version or semantic contract pinned to this snapshot is not available in this runtime.",
		}})
	case errors.Is(err, goldensnapshot.ErrSnapshotInputInvalid):
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": gin.H{
			"code": "GOLDEN_CASE_SNAPSHOT_INPUT_INVALID", "message": "The stored historical manifest or report does not match the snapshot's versioned input contract.",
		}})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{
			"code": "GOLDEN_CASE_SNAPSHOT_FAILED", "message": "The evaluation snapshot could not be recorded or read.",
		}})
	}
}
