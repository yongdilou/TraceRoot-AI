package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	claimapp "github.com/yongdilou/TraceRoot-AI/backend/internal/claim"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/goldenassessment"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/goldencase"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/investigation"
)

func TestBuildGoldenCaseReportDoesNotPromoteHypothesisTestPass(t *testing.T) {
	catalog, err := goldencase.LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	manifest, ok := catalog.Get("invoice-amount-recalculation")
	if !ok {
		t.Fatal("invoice manifest missing")
	}
	item := investigation.Investigation{
		ID: "a1a18888-122b-4c91-b2c5-7e4f2e7f4c11",
		ProjectID: "d9428888-122b-4c91-b2c5-7e4f2e7f4c11",
		InputAnchors: json.RawMessage(`{"commit_sha":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","deployment_id":"declared-prod-1","environment":"production"}`),
	}
	hypotheses := []dossierHypothesis{{
		Hypothesis: investigation.Hypothesis{
			ID: "b2b28888-122b-4c91-b2c5-7e4f2e7f4c22",
			AlternativeExplanations: []string{"Rounding before aggregation", "Mutable reference data"},
		},
		Tests: []investigation.HypothesisTestDetail{{
			HypothesisTest: investigation.HypothesisTest{
			ID: "d4d48888-122b-4c91-b2c5-7e4f2e7f4d44",
			ResultStatus: investigation.HypothesisTestPass,
			TestKind: investigation.HypothesisTestReproduction,
			},
		}},
	}}
	report := buildGoldenCaseReport(manifest, item, hypotheses, nil, nil, nil, true)
	if report.Conclusion != goldencase.ConclusionInconclusive {
		t.Fatalf("expected conservative conclusion, got %q", report.Conclusion)
	}
	if report.RuntimeIdentity.Status != "UNRESOLVED" {
		t.Fatalf("declared anchors must not resolve runtime identity: %+v", report.RuntimeIdentity)
	}
	if report.ObservabilityStatus != "UNKNOWN" {
		t.Fatalf("observability must remain unknown: %q", report.ObservabilityStatus)
	}
	if len(report.Checks) != len(manifest.RequiredChecks) {
		t.Fatalf("expected every manifest check to be represented, got %d", len(report.Checks))
	}
	for _, check := range report.Checks {
		if check.Status != goldencase.CheckUnknown {
			t.Fatalf("hypothesis-test PASS must not promote check %q: %q", check.ID, check.Status)
		}
	}
	if len(report.AlternativesConsidered) != 2 {
		t.Fatalf("expected only the two recorded alternatives, got %#v", report.AlternativesConsidered)
	}
	if !containsExact(report.UnknownCodes, "VERSION_UNRESOLVED") ||
		!containsExact(report.UnknownCodes, "OBSERVABILITY_INSUFFICIENT") {
		t.Fatalf("required unknown codes were not preserved: %#v", report.UnknownCodes)
	}
}

func TestBuildGoldenCaseReportPreservesEvidenceRelationsAndMissingProvenance(t *testing.T) {
	catalog, err := goldencase.LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	manifest, _ := catalog.Get("logistics-bulk-owner-update")
	investigationID := "a1a18888-122b-4c91-b2c5-7e4f2e7f4c11"
	projectID := "d9428888-122b-4c91-b2c5-7e4f2e7f4c11"
	evidenceID := "c3c38888-122b-4c91-b2c5-7e4f2e7f4c33"
	item := investigation.Investigation{ID: investigationID, ProjectID: projectID}
	dossierEvidence := []dossierEvidence{{
		EvidenceID: evidenceID,
		EvidenceType: "GIT_BLOB",
		ContentHash: strings.Repeat("a", 64),
		LifecycleStatus: "ACTIVE",
		TaintLabels: []string{"untrusted_repository_source"},
	}}
	claims := []claimapp.Claim{{
		ID: "claim-1",
		Statement: "The query builder omits one predicate for an empty identifier set.",
		EpistemicStatus: "INFERRED",
		ApprovalStatus: "DRAFT",
		ValidationStatus: "NOT_TESTED",
		Evidence: []claimapp.ClaimEvidence{{
			EvidenceID: evidenceID,
			RelationType: claimapp.RelationDerivedFrom,
			Rationale: "The claim was derived from the inspected source blob.",
			EvidenceType: "GIT_BLOB",
			ContentHash: strings.Repeat("a", 64),
			LifecycleStatus: "ACTIVE",
			TaintLabels: []string{"untrusted_repository_source"},
		}},
	}}
	report := buildGoldenCaseReport(manifest, item, nil, dossierEvidence, claims, nil, true)
	if len(report.Claims) != 1 || len(report.Claims[0].EvidenceLinks) != 1 {
		t.Fatalf("claim/evidence relation was not preserved: %#v", report.Claims)
	}
	if report.Claims[0].EvidenceLinks[0].Relation != "DERIVED_FROM" {
		t.Fatalf("DERIVED_FROM was rewritten: %#v", report.Claims[0].EvidenceLinks[0])
	}
	if len(report.Evidence) != 1 || report.Evidence[0].SourceLocator != "" || report.Evidence[0].SourceVersion != "" {
		t.Fatalf("the adapter must not invent missing source provenance: %#v", report.Evidence)
	}
	if report.Evidence[0].ContentHash != strings.Repeat("a", 64) {
		t.Fatal("content hash should be retained without modification")
	}
}

func TestGoldenCaseEvaluationRouteIsReadOnlyAndRejectsUnknownCase(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := &fakeLifecycleRepository{}
	repo.item = investigation.Investigation{
		ID: "a1a18888-122b-4c91-b2c5-7e4f2e7f4c11",
		ProjectID: "d9428888-122b-4c91-b2c5-7e4f2e7f4c11",
		Title: "Invoice mismatch",
		ProblemStatement: "Submitted amount differs from persisted amount.",
		Status: "CREATED",
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
	}
	router := gin.New()
	api := router.Group("/api/v1")
	ids := registerGoldenCaseEvaluationRoutes(api, investigation.NewService(repo), nil, nil, nil)
	if len(ids) != 2 {
		t.Fatalf("expected two registered case manifests, got %#v", ids)
	}

	missing := httptest.NewRecorder()
	router.ServeHTTP(missing, httptest.NewRequest(http.MethodGet,
		"/api/v1/investigations/"+repo.item.ID+"/golden-case-evaluation", nil))
	if missing.Code != http.StatusBadRequest {
		t.Fatalf("expected missing case_id to be rejected, got %d", missing.Code)
	}
	unknown := httptest.NewRecorder()
	router.ServeHTTP(unknown, httptest.NewRequest(http.MethodGet,
		"/api/v1/investigations/"+repo.item.ID+"/golden-case-evaluation?case_id=not-a-case", nil))
	if unknown.Code != http.StatusNotFound {
		t.Fatalf("expected unknown case_id to be rejected, got %d", unknown.Code)
	}
	valid := httptest.NewRecorder()
	router.ServeHTTP(valid, httptest.NewRequest(http.MethodGet,
		"/api/v1/investigations/"+repo.item.ID+"/golden-case-evaluation?case_id=invoice-amount-recalculation", nil))
	if valid.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", valid.Code, valid.Body.String())
	}
	if valid.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("evaluation preview must not be cached")
	}
	var response goldenCasePreviewResponse
	if err := json.Unmarshal(valid.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.Mode != "READ_ONLY_DERIVED_PREVIEW" || response.Evaluation.Status != goldencase.StatusInconclusive {
		t.Fatalf("unexpected read-only preview: %+v", response)
	}
	if repo.item.Status != "CREATED" {
		t.Fatal("evaluation preview must not mutate the investigation")
	}
}


func TestApplyGoldenCaseAssessmentsUsesLatestEvidenceMetadata(t *testing.T) {
	catalog, err := goldencase.LoadCatalog()
	if err != nil { t.Fatal(err) }
	manifest, _ := catalog.Get("invoice-amount-recalculation")
	report := buildGoldenCaseReport(manifest, investigation.Investigation{
		ID: "a1a18888-122b-4c91-b2c5-7e4f2e7f4c11",
	}, nil, nil, nil, nil, false)
	evidenceID := "c3c38888-122b-4c91-b2c5-7e4f2e7f4c33"
	applyGoldenCaseAssessments(&report, []goldenassessment.Assessment{{
		CaseID: manifest.ID,
		CheckID: "currency_minor_units",
		RevisionNo: 2,
		Status: goldenassessment.StatusPass,
		Rationale: "Currency scale and minor-unit conversion were inspected.",
		Evidence: []goldenassessment.EvidenceLink{{
			EvidenceID: evidenceID,
			EvidenceType: "GIT_BLOB",
			SourceLocator: []byte(`{"repository":"demo","path":"billing/amount.go"}`),
			SourceVersion: strings.Repeat("a", 40),
			ContentHash: strings.Repeat("b", 64),
			LifecycleStatus: "ACTIVE",
			TaintLabels: []string{"untrusted_repository_source"},
		}},
	}})
	var check *goldencase.CheckResult
	for i := range report.Checks {
		if report.Checks[i].ID == "currency_minor_units" { check = &report.Checks[i]; break }
	}
	if check == nil || check.Status != goldencase.CheckPass || len(check.EvidenceIDs) != 1 || check.EvidenceIDs[0] != evidenceID {
		t.Fatalf("latest case-check assessment was not applied: %+v", check)
	}
	var evidence *goldencase.Evidence
	for i := range report.Evidence {
		if report.Evidence[i].ID == evidenceID { evidence = &report.Evidence[i]; break }
	}
	if evidence == nil || evidence.SourceLocator == "" || evidence.SourceVersion != strings.Repeat("a", 40) {
		t.Fatalf("current evidence provenance was not carried into the report: %+v", evidence)
	}
	if evidence.LifecycleStatus != "ACTIVE" || len(evidence.TaintLabels) != 1 {
		t.Fatalf("current lifecycle or taint labels were lost: %+v", evidence)
	}
}


func TestApplyGoldenCaseAssessmentsClearsMissingCheckCodeWhenAllChecksRecorded(t *testing.T) {
	catalog, err := goldencase.LoadCatalog()
	if err != nil { t.Fatal(err) }
	manifest, _ := catalog.Get("invoice-amount-recalculation")
	report := buildGoldenCaseReport(manifest, investigation.Investigation{
		ID: "a1a18888-122b-4c91-b2c5-7e4f2e7f4c11",
	}, nil, nil, nil, nil, false)
	evidenceID := "c3c38888-122b-4c91-b2c5-7e4f2e7f4c33"
	assessments := make([]goldenassessment.Assessment, 0, len(manifest.RequiredChecks))
	for _, requirement := range manifest.RequiredChecks {
		assessments = append(assessments, goldenassessment.Assessment{
			CaseID: manifest.ID,
			CheckID: requirement.ID,
			Status: goldenassessment.StatusPass,
			Rationale: "The required source evidence was reviewed for this manifest check.",
			Evidence: []goldenassessment.EvidenceLink{{
				EvidenceID: evidenceID,
				RelationType: goldenassessment.RelationSupports,
				Rationale: "This source evidence supports the recorded check assessment.",
				EvidenceType: "GIT_BLOB",
				SourceLocator: []byte(`{"repository":"demo","path":"billing/amount.go"}`),
				SourceVersion: strings.Repeat("a", 40),
				ContentHash: strings.Repeat("b", 64),
				LifecycleStatus: "ACTIVE",
				TaintLabels: []string{"untrusted_repository_source"},
			}},
		})
	}
	applyGoldenCaseAssessments(&report, assessments)
	if containsExact(report.UnknownCodes, "CASE_CHECK_ASSESSMENT_NOT_RECORDED") {
		t.Fatalf("complete check assessment set must clear missing-check code: %#v", report.UnknownCodes)
	}
	for _, check := range report.Checks {
		if check.Status != goldencase.CheckPass {
			t.Fatalf("check %q was not updated: %q", check.ID, check.Status)
		}
	}
}

func containsExact(values []string, expected string) bool {
	for _, value := range values {
		if value == expected {
			return true
		}
	}
	return false
}
