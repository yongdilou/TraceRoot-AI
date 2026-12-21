package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/deploymentbaseline"
)

type deploymentBaselineStoreStub struct { created deploymentbaseline.CreateInput; filter deploymentbaseline.ListFilter; latest deploymentbaseline.Record }
func(s *deploymentBaselineStoreStub) Create(_ context.Context,in deploymentbaseline.CreateInput)(deploymentbaseline.Record,error){s.created=in;return deploymentbaseline.Record{ID:"baseline-1",TrustStatus:"ANONYMOUS_DECLARATION"},nil}
func(s *deploymentBaselineStoreStub) List(_ context.Context,in deploymentbaseline.ListFilter)([]deploymentbaseline.Record,error){s.filter=in;return []deploymentbaseline.Record{},nil}
func(s *deploymentBaselineStoreStub) Latest(context.Context,string,string,string)(deploymentbaseline.Record,error){return s.latest,nil}
type deploymentBaselineAncestryStub struct{}
func(deploymentBaselineAncestryStub) CheckAncestry(context.Context,string,string,string)(string,error){return "SAME_COMMIT",nil}

func TestCreateDeploymentBaselineRoute(t *testing.T){
	gin.SetMode(gin.TestMode)
	store:=&deploymentBaselineStoreStub{}
	service:=deploymentbaseline.NewService(store,nil)
	router:=gin.New()
	registerDeploymentBaselineRoutes(router.Group("/api/v1"),service)
	body:=`{"repository_id":"123e4567-e89b-12d3-a456-426614174001","environment":"Production","deployment_id":"deploy-1","commit_sha":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","source_kind":"MANUAL_DECLARATION","attestation_note":"Copied from the release deployment record."}`
	rec:=httptest.NewRecorder()
	req:=httptest.NewRequest(http.MethodPost,"/api/v1/projects/123e4567-e89b-12d3-a456-426614174000/deployment-baselines",strings.NewReader(body))
	router.ServeHTTP(rec,req)
	if rec.Code!=http.StatusCreated{t.Fatalf("status=%d body=%s",rec.Code,rec.Body.String())}
	if store.created.Environment!="production"||store.created.SourceKind!=deploymentbaseline.SourceManualDeclaration{t.Fatalf("unexpected create input: %+v",store.created)}
	var got map[string]any
	if err:=json.Unmarshal(rec.Body.Bytes(),&got);err!=nil{t.Fatal(err)}
	if got["trust_status"]!="ANONYMOUS_DECLARATION"{t.Fatalf("trust status was overstated: %v",got["trust_status"])}
}

func TestDeploymentBaselineCompareRoute(t *testing.T){
	gin.SetMode(gin.TestMode)
	store:=&deploymentBaselineStoreStub{latest:deploymentbaseline.Record{CommitSHA:"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}}
	service:=deploymentbaseline.NewService(store,deploymentBaselineAncestryStub{})
	router:=gin.New()
	registerDeploymentBaselineRoutes(router.Group("/api/v1"),service)
	rec:=httptest.NewRecorder()
	req:=httptest.NewRequest(http.MethodGet,"/api/v1/projects/123e4567-e89b-12d3-a456-426614174000/deployment-baselines/compare?repository_id=123e4567-e89b-12d3-a456-426614174001&environment=prod&commit_sha=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",nil)
	router.ServeHTTP(rec,req)
	if rec.Code!=http.StatusOK{t.Fatalf("status=%d body=%s",rec.Code,rec.Body.String())}
	if rec.Header().Get("Cache-Control")!="no-store"{t.Fatal("expected no-store")}
}

func TestDeploymentBaselineRejectsInvalidPagination(t *testing.T){
	gin.SetMode(gin.TestMode)
	service:=deploymentbaseline.NewService(&deploymentBaselineStoreStub{},nil)
	router:=gin.New()
	registerDeploymentBaselineRoutes(router.Group("/api/v1"),service)
	rec:=httptest.NewRecorder()
	req:=httptest.NewRequest(http.MethodGet,"/api/v1/projects/123e4567-e89b-12d3-a456-426614174000/deployment-baselines?limit=101",nil)
	router.ServeHTTP(rec,req)
	if rec.Code!=http.StatusBadRequest{t.Fatalf("status=%d, want 400",rec.Code)}
}
