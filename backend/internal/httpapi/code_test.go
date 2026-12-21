package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/gitreadonly"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/repository"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/sourcecode"
)

type codeRepositoryLookupStub struct { item repository.Repository }
func (s codeRepositoryLookupStub) GetByID(context.Context, string) (repository.Repository, error) {
	return s.item, nil
}

type codeReaderStub struct { snapshot gitreadonly.FileSnapshot }
func (s codeReaderStub) ReadFile(context.Context, string, string, string) (gitreadonly.FileSnapshot, error) {
	return s.snapshot, nil
}

type codeEvidenceStub struct{}
func (codeEvidenceStub) CreateGitBlobEvidence(context.Context, string, gitreadonly.FileSnapshot, string) (string, error) {
	return "evidence-code-1", nil
}

func TestPinnedCodeReadRouteReturnsEvidenceReference(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const repositoryID = "e9428888-122b-4c91-b2c5-7e4f2e7f4c11"
	const projectID = "d9428888-122b-4c91-b2c5-7e4f2e7f4c11"
	const commitSHA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	service := sourcecode.NewService(
		codeRepositoryLookupStub{item: repository.Repository{ID: repositoryID, ProjectID: projectID}},
		codeReaderStub{snapshot: gitreadonly.FileSnapshot{
			RepositoryID: repositoryID, CommitSHA: commitSHA, Path: "main.go",
			BlobSHA: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
			ContentSHA256: "original-sha", SizeBytes: 12, Content: []byte("package main"),
		}},
		codeEvidenceStub{},
	)
	router := newTestRouter(Dependencies{CodeReadService: service})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet,
		"/api/v1/repositories/"+repositoryID+"/files?commit_sha="+commitSHA+"&path=main.go", nil)
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var result sourcecode.File
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.EvidenceID != "evidence-code-1" || result.Content != "package main" || result.ContentSHA256 != "original-sha" {
		t.Fatalf("unexpected code response: %#v", result)
	}
}

func TestPinnedCodeReadRouteRequiresCommitAndPath(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := newTestRouter(Dependencies{CodeReadService: sourcecode.NewService(nil, nil, nil)})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/repositories/e9428888-122b-4c91-b2c5-7e4f2e7f4c11/files", nil)
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
}
