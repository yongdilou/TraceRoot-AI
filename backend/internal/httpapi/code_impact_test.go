package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/codeimpact"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/deploymentbaseline"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/gitreadonly"
)

type codeImpactBaselineStub struct{}

func (codeImpactBaselineStub) Latest(context.Context, string, string, string) (deploymentbaseline.Record, error) {
	return deploymentbaseline.Record{
		CommitSHA: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		RepositoryName: "orders", TrustStatus: "ANONYMOUS_DECLARATION",
	}, nil
}

type codeImpactGitStub struct{}

func (codeImpactGitStub) CheckAncestry(context.Context, string, string, string) (string, error) {
	return gitreadonly.AncestryAncestor, nil
}

func (codeImpactGitStub) DiffPaths(context.Context, string, string, string, int) ([]gitreadonly.ChangedPath, bool, error) {
	return []gitreadonly.ChangedPath{{Path: "internal/order.go", ChangeType: "M"}}, false, nil
}

type codeImpactStoreStub struct{}

func (codeImpactStoreStub) AnalyzeChangedPaths(context.Context, string, string, string, string, []gitreadonly.ChangedPath) ([]codeimpact.FileChange, []codeimpact.Impact, bool, error) {
	return []codeimpact.FileChange{{Path: "internal/order.go", BaseIndexStatus: "INDEXED"}},
		[]codeimpact.Impact{{SubjectKind: "CLAIM", ImpactStatus: "POTENTIALLY_AFFECTED"}}, false, nil
}

func (codeImpactStoreStub) AnalyzeCallGraph(context.Context, string, string, string, string, []gitreadonly.ChangedPath, int, int, int) ([]codeimpact.CallGraph, bool, error) {
	return []codeimpact.CallGraph{
		{SnapshotSide: "BASELINE", AnalysisStatus: "NO_RESOLVED_CALLERS"},
		{SnapshotSide: "CANDIDATE", AnalysisStatus: "NO_RESOLVED_CALLERS"},
	}, false, nil
}

func TestCodeImpactRoute(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := codeimpact.NewService(codeImpactBaselineStub{}, codeImpactGitStub{}, codeImpactStoreStub{})
	router := gin.New()
	registerCodeImpactRoutes(router.Group("/api/v1"), service)
	request := httptest.NewRequest(http.MethodGet,
		"/api/v1/projects/123e4567-e89b-12d3-a456-426614174000/deployment-baselines/impact?repository_id=123e4567-e89b-12d3-a456-426614174001&environment=prod&candidate_commit_sha=bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
		nil,
	)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	if response.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("expected no-store")
	}
}
