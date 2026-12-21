package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/evidencegraph"
)

type fakeEvidenceGraphRepository struct { project string; limit int }
func (f *fakeEvidenceGraphRepository) ListContradictions(_ context.Context,project string,limit int)([]evidencegraph.Node,[]evidencegraph.Edge,bool,error){
	f.project,f.limit=project,limit
	return []evidencegraph.Node{{ID:"claim-1",Kind:"CLAIM"}},[]evidencegraph.Edge{{ID:"edge-1",RelationType:"CLAIM_CONFLICT"}},false,nil
}
func TestEvidenceConflictGraphRoute(t *testing.T){
	gin.SetMode(gin.TestMode)
	repo:=&fakeEvidenceGraphRepository{}
	router:=newTestRouter(Dependencies{EvidenceGraphService:evidencegraph.NewService(repo)})
	rec:=httptest.NewRecorder()
	req:=httptest.NewRequest(http.MethodGet,"/api/v1/projects/d9428888-122b-4c91-b2c5-7e4f2e7f4c11/evidence-conflicts?limit=40",nil)
	router.ServeHTTP(rec,req)
	if rec.Code!=http.StatusOK||repo.limit!=40{t.Fatalf("expected graph response, got %d: %s",rec.Code,rec.Body.String())}
}
