package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/investigation"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/goldenassessment"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/goldensnapshot"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/auditcorrelation"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/authn"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/projectaccess"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/negativeknowledge"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/evidencegraph"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/investigationrunner"
	claimapp "github.com/yongdilou/TraceRoot-AI/backend/internal/claim"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/evidencelifecycle"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/codegraph"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/logsearch"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/project"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/repository"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/sourcecode"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/sourceindex"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/runtimetrace"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/reconciliation"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/deploymentbaseline"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/codeimpact"
)

type Dependencies struct {
	DB                   *pgxpool.Pool
	Authenticator        authn.Authenticator
	ProjectAccess        projectaccess.Store
	SystemAdminSubjects  []string
	ProjectService       *project.Service
	RepositoryService    *repository.Service
	CodeReadService      *sourcecode.Service
	CodeIndexService     *sourceindex.Service
	CodeGraphService     *codegraph.Service
	LogSearch            *logsearch.Service
	RuntimeTraces        *runtimetrace.Service
	InvestigationService *investigation.Service
	InvestigationRunner *investigationrunner.Service
	GoldenCaseAssessmentService *goldenassessment.Service
	GoldenCaseSnapshotService *goldensnapshot.Service
	EvidenceLifecycleService *evidencelifecycle.Service
	ClaimService *claimapp.Service
	NegativeKnowledgeService *negativeknowledge.Service
	EvidenceGraphService *evidencegraph.Service
	ReconciliationService *reconciliation.Service
	DeploymentBaselineService *deploymentbaseline.Service
	CodeImpactService *codeimpact.Service
	AuditCorrelationService *auditcorrelation.Service
	Logger               *slog.Logger
}

func NewRouter(deps Dependencies) *gin.Engine {
	if deps.Logger == nil {
		deps.Logger = slog.Default()
	}
	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	router.Use(gin.Recovery(), RequestID(), AccessLog(deps.Logger))

	router.GET("/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})
	router.GET("/readyz", func(c *gin.Context) {
		if deps.DB == nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{
				"status": "not_ready", "reason": "database_not_configured",
			})
			return
		}
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()
		if err := deps.DB.Ping(ctx); err != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{
				"status": "not_ready", "reason": "database_unavailable",
			})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ready"})
	})

	api := router.Group("/api/v1")
	api.Use(AuthenticationAndAuthorization(deps.Authenticator, deps.ProjectAccess, deps.SystemAdminSubjects))
	registerProjectRoutes(api, deps.ProjectService, deps.ProjectAccess)
	registerProjectMemberRoutes(api, deps.ProjectAccess)
	registerAuditCorrelationRoutes(api, deps.AuditCorrelationService)
	registerRepositoryRoutes(api, deps.RepositoryService)
	registerCodeRoutes(api, deps.CodeReadService)
	registerCodeIndexRoutes(api, deps.CodeIndexService)
	registerCodeGraphRoutes(api, deps.CodeGraphService)
	registerLogRoutes(api, deps.LogSearch)
	registerRuntimeTraceRoutes(api, deps.RuntimeTraces)
	registerInvestigationRoutes(api, deps.InvestigationService)
	registerInvestigationRunRoutes(api, deps.InvestigationRunner)
	registerInvestigationLifecycleRoutes(api, deps.InvestigationService)
	registerHypothesisTestRoutes(api, deps.InvestigationService)
	registerInvestigationDossierRoutes(api, deps.InvestigationService, deps.InvestigationRunner)
	registerGoldenCaseAssessmentRoutes(api, deps.GoldenCaseAssessmentService)
	goldenCaseIDs := registerGoldenCaseEvaluationRoutes(api, deps.InvestigationService, deps.InvestigationRunner, deps.ClaimService, deps.GoldenCaseAssessmentService)
	registerGoldenCaseEvaluationSnapshotRoutes(api, deps.InvestigationService, deps.InvestigationRunner, deps.ClaimService, deps.GoldenCaseAssessmentService, deps.GoldenCaseSnapshotService)
	registerEvidenceLifecycleRoutes(api, deps.EvidenceLifecycleService)
	registerClaimRoutes(api, deps.ClaimService)
	registerNegativeKnowledgeRoutes(api, deps.NegativeKnowledgeService)
	registerEvidenceGraphRoutes(api, deps.EvidenceGraphService)
	registerReconciliationRoutes(api, deps.ReconciliationService)
	registerDeploymentBaselineRoutes(api, deps.DeploymentBaselineService)
	registerCodeImpactRoutes(api, deps.CodeImpactService)
	api.GET("/meta", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"name": "TraceRoot AI", "api_version": "v1", "release": "foundation",
		})
	})
	api.GET("/capabilities", func(c *gin.Context) {
		implemented := []string{"health", "metadata", "read_only_policy_validation"}
		if deps.DB != nil {
			implemented = append(implemented, "readiness")
		}
		if deps.AuditCorrelationService != nil && deps.AuditCorrelationService.Enabled() {
			implemented = append(implemented, "project_request_id_correlation_timeline")
		}
		if deps.ProjectService != nil {
			implemented = append(implemented, "project_registry_crud")
		}
		if deps.RepositoryService != nil {
			implemented = append(implemented, "repository_registry_crud")
		}
		if deps.CodeReadService != nil {
			implemented = append(implemented, "commit_pinned_code_read_with_evidence_capture")
		}
		if deps.CodeIndexService != nil {
			implemented = append(implemented, "commit_scoped_structural_code_indexing")
		}
		if deps.CodeGraphService != nil {
			implemented = append(implemented, "commit_scoped_symbol_and_edge_queries", "bounded_call_chain_traversal")
		}
		if deps.LogSearch != nil {
			implemented = append(implemented, "bounded_log_search_with_evidence_capture")
		}
		if deps.RuntimeTraces != nil {
			implemented = append(implemented, "otlp_http_json_trace_ingest", "runtime_span_evidence_and_static_rpc_http_route_linking")
		}
		if deps.ClaimService != nil && deps.ClaimService.Enabled() {
			implemented = append(implemented, "claim_registry", "claim_evidence_relations", "claim_epistemic_state_transitions", "claim_event_history", "conflict_registry", "claim_revision_lineage")
		}
		if deps.NegativeKnowledgeService != nil && deps.NegativeKnowledgeService.Enabled() {
			implemented = append(implemented, "negative_knowledge_registry", "negative_knowledge_append_only_lifecycle", "negative_knowledge_evidence_provenance")
		}
		if deps.EvidenceGraphService != nil && deps.EvidenceGraphService.Enabled() {
			implemented = append(implemented, "evidence_conflict_graph_read", "evidence_dependency_freshness_read")
		}
		if deps.DeploymentBaselineService != nil && deps.DeploymentBaselineService.Enabled() {
			if deps.CodeImpactService != nil && deps.CodeImpactService.Enabled() {
				implemented = append(implemented, "commit_diff_path_impact_preview", "indexed_symbol_change_inventory", "direct_evidence_dependency_impact")
			}
			implemented = append(implemented, "deployment_baseline_registry", "append_only_deployment_declarations", "unverified_otel_deployment_observations")
			if deps.DeploymentBaselineService.AncestryEnabled() {
				implemented = append(implemented, "read_only_git_commit_ancestry_verification")
			}
		}
		if deps.ReconciliationService != nil && deps.ReconciliationService.Enabled() {
			implemented = append(implemented, "knowledge_reconciliation_preview", "read_only_evidence_revalidation_queue", "indexed_git_source_drift_detection")
		}
		if deps.EvidenceLifecycleService != nil && deps.EvidenceLifecycleService.Enabled() {
			implemented = append(implemented, "evidence_lifecycle_transitions", "evidence_lifecycle_audit_timeline")
		}
		if deps.InvestigationService != nil {
			implemented = append(implemented, "investigation_intake")
			if deps.InvestigationService.EventsEnabled() {
				implemented = append(implemented, "investigation_event_timeline")
			}
			if deps.InvestigationService.LifecycleEnabled() {
				implemented = append(implemented, "hypothesis_evidence_lifecycle", "hypothesis_status_transitions", "investigation_hypothesis_report_read")
			}
			if deps.InvestigationService.HypothesisTestsEnabled() {
				implemented = append(implemented, "hypothesis_test_lifecycle", "hypothesis_test_evidence_assessments", "immutable_hypothesis_test_results", "investigation_evidence_dossier_read")
			}
		}
		if len(goldenCaseIDs) > 0 {
			implemented = append(implemented, "golden_case_evaluation_preview")
		}
		if deps.GoldenCaseAssessmentService != nil && deps.GoldenCaseAssessmentService.Enabled() {
			implemented = append(implemented, "append_only_golden_case_check_assessments", "golden_case_check_assessment_evidence_links", "authenticated_principal_assessment_attribution")
		}
		var evaluatorIdentity any
		if deps.GoldenCaseSnapshotService != nil && deps.GoldenCaseSnapshotService.Enabled() {
			implemented = append(implemented, "immutable_golden_case_evaluation_snapshots", "golden_case_evaluation_snapshot_hashes", "golden_case_snapshot_event_attribution")
			if identity, identityErr := deps.GoldenCaseSnapshotService.EvaluatorIdentity(); identityErr == nil {
				evaluatorIdentity = identity
				implemented = append(implemented, "deterministic_evaluator_contract_fingerprint", "immutable_evaluator_contract_registry", "go_vcs_build_metadata_capture")
			}
			if deps.GoldenCaseSnapshotService.ReevaluationEnabled() {
				implemented = append(implemented, "version_pinned_historical_golden_case_reevaluation", "append_only_golden_case_reevaluation_history")
			}
		}
		if deps.InvestigationRunner != nil && deps.InvestigationRunner.Enabled() {
			implemented = append(implemented, "bounded_investigation_evidence_collection_run", "append_only_investigation_tool_step_timeline")
		}
		c.JSON(http.StatusOK, gin.H{
			"implemented": implemented,
			"golden_case_cases": goldenCaseIDs,
			"golden_case_evaluator_identity": evaluatorIdentity,
			"planned": []string{
				"git_mirror_ingestion", "cross_layer_semantic_code_graph", "requirement_reverse_engineering",
				"autonomous_root_cause_reasoning", "scheduled_patrol", "authenticated_deployment_attestation", "scheduled_knowledge_revalidation",
			},
			"note": "Planned capabilities are not represented as implemented functionality.",
		})
	})
	return router
}
