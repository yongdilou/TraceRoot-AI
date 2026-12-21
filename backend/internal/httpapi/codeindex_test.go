package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/codeindex"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/gitreadonly"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/repository"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/sourceindex"
)

type indexRouteRepoStub struct{ item repository.Repository }
func (s indexRouteRepoStub) GetByID(context.Context,string)(repository.Repository,error){return s.item,nil}

type indexRouteTreeStub struct{ tree gitreadonly.TreeSnapshot }
func (s indexRouteTreeStub) ListFiles(context.Context,string,string,int)(gitreadonly.TreeSnapshot,error){return s.tree,nil}

type indexRouteFileStub struct{ snapshot gitreadonly.FileSnapshot }
func (s indexRouteFileStub) ReadFile(context.Context,string,string,string)(gitreadonly.FileSnapshot,error){return s.snapshot,nil}

type indexRouteRecorderStub struct{}
func (indexRouteRecorderStub) CreateCodeIndex(context.Context,string,string,string,codeindex.Result)(string,error){return "snapshot-route-1",nil}

func TestCreateCodeIndexRouteReturnsSnapshotSummary(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const repositoryID="e9428888-122b-4c91-b2c5-7e4f2e7f4c11"
	const projectID="d9428888-122b-4c91-b2c5-7e4f2e7f4c11"
	const commitSHA="aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	service:=sourceindex.NewService(
		indexRouteRepoStub{item:repository.Repository{ID:repositoryID,ProjectID:projectID,AccessMode:"READ_ONLY"}},
		indexRouteTreeStub{tree:gitreadonly.TreeSnapshot{RepositoryID:repositoryID,CommitSHA:commitSHA,TreeSHA:"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",Paths:[]string{"main.go"}}},
		indexRouteFileStub{snapshot:gitreadonly.FileSnapshot{RepositoryID:repositoryID,CommitSHA:commitSHA,Path:"main.go",BlobSHA:"cccccccccccccccccccccccccccccccccccccccc",ContentSHA256:"source-hash",Content:[]byte("package main\nfunc main() {}\n")}},
		indexRouteRecorderStub{},
	)
	router:=newTestRouter(Dependencies{CodeIndexService:service})
	request:=httptest.NewRequest(http.MethodPost,"/api/v1/repositories/"+repositoryID+"/index",strings.NewReader(`{"commit_sha":"`+commitSHA+`","max_files":10}`))
	request.Header.Set("Content-Type","application/json")
	response:=httptest.NewRecorder()
	router.ServeHTTP(response,request)
	if response.Code!=http.StatusOK{t.Fatalf("expected 200, got %d: %s",response.Code,response.Body.String())}
	var body map[string]any
	if err:=json.Unmarshal(response.Body.Bytes(),&body);err!=nil{t.Fatal(err)}
	if body["snapshot_id"]!="snapshot-route-1"||body["status"]!="INDEXED"{
		t.Fatalf("unexpected index response: %#v",body)
	}
	if body["symbols"].(float64)<2{t.Fatalf("expected symbols in response: %#v",body)}
}

func TestCreateCodeIndexRouteRequiresCommitSHA(t *testing.T){
	gin.SetMode(gin.TestMode)
	router:=newTestRouter(Dependencies{CodeIndexService:sourceindex.NewService(nil,nil,nil,nil)})
	response:=httptest.NewRecorder()
	request:=httptest.NewRequest(http.MethodPost,"/api/v1/repositories/e9428888-122b-4c91-b2c5-7e4f2e7f4c11/index",strings.NewReader("{}"))
	router.ServeHTTP(response,request)
	if response.Code!=http.StatusBadRequest{t.Fatalf("expected 400, got %d: %s",response.Code,response.Body.String())}
}
