package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/config"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/auditcorrelation"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/authn"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/codegraph"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/elasticsearch"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/gitreadonly"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/httpapi"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/investigation"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/goldenassessment"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/goldensnapshot"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/goldencase"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/negativeknowledge"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/evidencegraph"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/investigationrunner"
	claimapp "github.com/yongdilou/TraceRoot-AI/backend/internal/claim"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/evidencelifecycle"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/logsearch"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/postgres"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/project"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/repository"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/sourcecode"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/sourceindex"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/runtimetrace"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/reconciliation"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/deploymentbaseline"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/codeimpact"
)

func main() {
	cfg := config.Load()
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))
	slog.SetDefault(logger)

	var tokenAuthenticator authn.Authenticator
	if cfg.AuthIntrospectionURL != "" {
		introspector, err := authn.NewIntrospector(authn.IntrospectionConfig{
			Endpoint: cfg.AuthIntrospectionURL,
			Issuer: cfg.AuthIssuer,
			Audience: cfg.AuthAudience,
			ClientID: cfg.AuthClientID,
			ClientSecret: cfg.AuthClientSecret,
			Timeout: cfg.AuthTimeout,
		})
		if err != nil {
			logger.Error("configure OAuth2 token introspection", "error", err)
			os.Exit(1)
		}
		tokenAuthenticator = introspector
	} else if cfg.AppEnv == "production" {
		logger.Error("AUTH_INTROSPECTION_URL, AUTH_ISSUER, AUTH_AUDIENCE, AUTH_CLIENT_ID and AUTH_CLIENT_SECRET are required in production")
		os.Exit(1)
	} else {
		logger.Warn("OAuth2 authentication is not configured; protected API routes will fail closed")
	}

	var pool *pgxpool.Pool
	if cfg.DatabaseURL != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		created, err := pgxpool.New(ctx, cfg.DatabaseURL)
		if err != nil {
			logger.Error("create database pool", "error", err)
			os.Exit(1)
		}
		if err := created.Ping(ctx); err != nil {
			logger.Error("database is unavailable", "error", err)
			created.Close()
			os.Exit(1)
		}
		pool = created
		defer pool.Close()
	}

	var projectService *project.Service
	var repositoryService *repository.Service
	var codeReadService *sourcecode.Service
	var codeIndexService *sourceindex.Service
	var codeGraphService *codegraph.Service
	var gitClient *gitreadonly.Client
	if pool != nil {
		projectService = project.NewService(postgres.NewProjectRepository(pool))
		repositoryStore := postgres.NewRepositoryRepository(pool)
		repositoryService = repository.NewService(repositoryStore)
		codeIndexStore := postgres.NewCodeIndexRepository(pool)
		codeGraphService = codegraph.NewService(repositoryService, codeIndexStore)

		if cfg.GitMirrorRoot != "" {
			createdGitClient, err := gitreadonly.NewClient(cfg.GitMirrorRoot, cfg.GitBinary, cfg.GitMaxBlobBytes)
			if err != nil {
				logger.Error("configure read-only Git mirror", "error", err)
				os.Exit(1)
			}
			gitClient = createdGitClient
			codeReadService = sourcecode.NewService(
				repositoryService,
				gitClient,
				postgres.NewEvidenceRepository(pool),
			)
			codeIndexService = sourceindex.NewService(
				repositoryService,
				gitClient,
				gitClient,
				codeIndexStore,
			)
		}
	} else if cfg.GitMirrorRoot != "" {
		logger.Warn("Git mirror is configured but code reading is disabled because PostgreSQL is required for repository lookup and evidence persistence")
	}

	var auditCorrelationService *auditcorrelation.Service
	var investigationService *investigation.Service
	var goldenCaseAssessmentService *goldenassessment.Service
	var goldenCaseSnapshotService *goldensnapshot.Service
	var evidenceLifecycleService *evidencelifecycle.Service
	var claimService *claimapp.Service
	var runtimeTraceService *runtimetrace.Service
	var negativeKnowledgeService *negativeknowledge.Service
	var evidenceGraphService *evidencegraph.Service
	var reconciliationService *reconciliation.Service
	var deploymentBaselineService *deploymentbaseline.Service
	var deploymentBaselineStore *postgres.DeploymentBaselineRepository
	var codeImpactService *codeimpact.Service
	var investigationEventStore *postgres.InvestigationEventRepository
	if pool != nil {
		auditCorrelationService = auditcorrelation.NewService(postgres.NewAuditCorrelationRepository(pool))
		investigationStore := postgres.NewInvestigationRepository(pool)
		investigationEventStore = postgres.NewInvestigationEventRepository(pool)
		investigationService = investigation.NewServiceWithEvents(investigationStore, investigationEventStore)
		goldenCaseCatalog, catalogErr := goldencase.LoadCatalog()
		if catalogErr != nil {
			logger.Error("load golden-case manifests", "error", catalogErr)
			os.Exit(1)
		}
		goldenCaseAssessmentService = goldenassessment.NewService(
			postgres.NewGoldenCaseAssessmentRepository(pool), investigationService, goldenCaseCatalog,
		)
		evaluatorIdentity, identityErr := goldenCaseCatalog.EvaluatorIdentity()
		if identityErr != nil {
			logger.Error("derive golden-case evaluator identity", "error", identityErr)
			os.Exit(1)
		}
		goldenCaseSnapshotRepository := postgres.NewGoldenCaseEvaluationSnapshotRepository(pool)
		goldenCaseSnapshotService = goldensnapshot.NewServiceWithIdentity(goldenCaseSnapshotRepository, evaluatorIdentity)
		identityCtx, identityCancel := context.WithTimeout(context.Background(), 5*time.Second)
		if err := goldenCaseSnapshotService.RegisterEvaluatorContract(identityCtx); err != nil {
			identityCancel()
			logger.Error("register immutable golden-case evaluator contract", "error", err)
			os.Exit(1)
		}
		identityCancel()
		evidenceLifecycleService = evidencelifecycle.NewService(postgres.NewEvidenceLifecycleRepository(pool))
		claimService = claimapp.NewService(postgres.NewClaimRepository(pool))
		negativeKnowledgeService = negativeknowledge.NewService(postgres.NewNegativeKnowledgeRepository(pool))
		evidenceGraphService = evidencegraph.NewService(postgres.NewEvidenceConflictGraphRepository(pool))
		reconciliationService = reconciliation.NewService(postgres.NewReconciliationRepository(pool))
		deploymentBaselineStore = postgres.NewDeploymentBaselineRepository(pool)
		deploymentBaselineService = deploymentbaseline.NewService(deploymentBaselineStore, gitClient)
		if gitClient != nil {
			codeImpactService = codeimpact.NewService(deploymentBaselineStore, gitClient, postgres.NewCodeImpactRepository(pool))
		}
		runtimeTraceService = runtimetrace.NewService(postgres.NewEvidenceRepository(pool))
	}

	var logsService *logsearch.Service
	if cfg.ESBaseURL != "" {
		if pool == nil {
			logger.Warn("Elasticsearch connector is configured but log search is disabled because evidence persistence requires PostgreSQL")
		} else {
			esClient, err := elasticsearch.NewClient(elasticsearch.Config{
				BaseURL: cfg.ESBaseURL,
				Username: cfg.ESUsername,
				Password: cfg.ESPassword,
				APIKey: cfg.ESAPIKey,
				AllowedIndexPatterns: cfg.ESAllowedIndexPatterns,
				Timeout: cfg.ESTimeout,
				MaxQueryBytes: cfg.ESMaxQueryBytes,
				MaxResponseBytes: cfg.ESMaxResponseBytes,
			})
			if err != nil {
				logger.Error("configure Elasticsearch connector", "error", err)
				os.Exit(1)
			}
			logsService = logsearch.NewService(
				esClient,
				postgres.NewEvidenceRepository(pool),
				logsearch.FieldNames{
					Timestamp: cfg.ESTimestampField,
					RequestID: cfg.ESRequestIDField,
					TraceID: cfg.ESTraceIDField,
					BusinessID: cfg.ESBusinessIDField,
					Service: cfg.ESServiceField,
					CommitSHA: cfg.ESCommitSHAField,
					DeploymentID: cfg.ESDeploymentIDField,
					Environment: cfg.ESEnvironmentField,
				},
			)
		}
	}

	var investigationRunService *investigationrunner.Service
	if pool != nil && investigationService != nil && investigationEventStore != nil {
		var runLogs investigationrunner.LogSearcher
		if logsService != nil {
			runLogs = logsService
		}
		var runTraces investigationrunner.RuntimeTraceReader
		if runtimeTraceService != nil {
			runTraces = runtimeTraceService
		}
		var runCodeGraph investigationrunner.CodeGraphReader
		if codeGraphService != nil {
			runCodeGraph = codeGraphService
		}
		var runSource investigationrunner.SourceReader
		if codeReadService != nil {
			runSource = codeReadService
		}
		var runRepositories investigationrunner.RepositoryReader
		if repositoryService != nil {
			runRepositories = repositoryService
		}
		investigationRunService = investigationrunner.NewService(
			investigationService,
			investigationEventStore,
			postgres.NewInvestigationRunRepository(pool),
			runLogs,
			runTraces,
			runCodeGraph,
			runSource,
			runRepositories,
		)
	}

	router := httpapi.NewRouter(httpapi.Dependencies{
		DB: pool,
		ProjectService: projectService,
		Authenticator: tokenAuthenticator,
		ProjectAccess: func() *postgres.ProjectAccessRepository {
			if pool == nil { return nil }
			return postgres.NewProjectAccessRepository(pool)
		}(),
		SystemAdminSubjects: cfg.AuthSystemAdmins,
		RepositoryService: repositoryService,
		CodeReadService: codeReadService,
		CodeIndexService: codeIndexService,
		CodeGraphService: codeGraphService,
		LogSearch: logsService,
		RuntimeTraces: runtimeTraceService,
		InvestigationService: investigationService,
		InvestigationRunner: investigationRunService,
		GoldenCaseAssessmentService: goldenCaseAssessmentService,
		GoldenCaseSnapshotService: goldenCaseSnapshotService,
		EvidenceLifecycleService: evidenceLifecycleService,
		ClaimService: claimService,
		NegativeKnowledgeService: negativeKnowledgeService,
		EvidenceGraphService: evidenceGraphService,
		ReconciliationService: reconciliationService,
		DeploymentBaselineService: deploymentBaselineService,
		CodeImpactService: codeImpactService,
		AuditCorrelationService: auditCorrelationService,
		Logger: logger,
	})
	server := &http.Server{
		Addr: cfg.HTTPAddr, Handler: router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 15 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout: 60 * time.Second,
	}

	go func() {
		logger.Info("TraceRoot API listening", "addr", cfg.HTTPAddr, "env", cfg.AppEnv)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("http server stopped", "error", err)
			os.Exit(1)
		}
	}()

	stop, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()
	<-stop.Done()

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		logger.Error("graceful shutdown failed", "error", err)
	}
}
