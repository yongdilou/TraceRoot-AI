package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/codegraph"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/repository"
)

const codeGraphRepositoryID = "e9428888-122b-4c91-b2c5-7e4f2e7f4c11"
const codeGraphCommitSHA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

type codeGraphRepoStub struct{}
func (codeGraphRepoStub) GetByID(context.Context,string)(repository.Repository,error){
	return repository.Repository{ID:codeGraphRepositoryID,AccessMode:"READ_ONLY"},nil
}

type codeGraphStoreStub struct{}
func (codeGraphStoreStub) GetSnapshotSummary(context.Context,string,string)(codegraph.SnapshotSummary,error){
	return codegraph.SnapshotSummary{
		SnapshotID:"snapshot-graph-1",RepositoryID:codeGraphRepositoryID,
		CommitSHA:codeGraphCommitSHA,TreeSHA:"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
		ParserVersion:"go-ast-v1",Status:"INDEXED",CreatedAt:time.Now(),Files:3,Symbols:12,Edges:9,
	},nil
}
func (codeGraphStoreStub) ListSymbols(context.Context,string,string,string,string,int,int)([]codegraph.Symbol,int,error){
	return []codegraph.Symbol{{ID:"symbol-1",Key:"go:main.go:FUNCTION:main",Kind:"FUNCTION",Name:"main",Path:"main.go",Language:"GO",LineStart:1}},1,nil
}
func (codeGraphStoreStub) ListEdges(context.Context,string,string,string,string,int,int)([]codegraph.Edge,int,error){
	return []codegraph.Edge{{ID:"edge-1",RelationType:"CALLS",SourceName:"main",SourcePath:"main.go",TargetRef:"helper",ResolutionStatus:"RESOLVED",LineNumber:5}},1,nil
}
func (codeGraphStoreStub) TraceCallChain(context.Context,string,string,string,int,int)(codegraph.CallChain,error){
	root:=codegraph.Symbol{ID:"symbol-1",Key:"go:main.go:FUNCTION:main",Kind:"FUNCTION",Name:"main",Path:"main.go",Language:"GO",LineStart:1}
	db:=codegraph.Symbol{ID:"symbol-2",Key:"sql:main.go:main:5",Kind:"SQL_OPERATION",Name:"SELECT",Path:"main.go",Language:"GO",LineStart:5,Signature:"SQL SELECT · orders"}
	return codegraph.CallChain{Root:root,Nodes:[]codegraph.Symbol{root,db},Edges:[]codegraph.Edge{{ID:"edge-sql",RelationType:"EXECUTES_SQL",SourceName:"main",SourcePath:"main.go",TargetName:"SELECT",TargetPath:"main.go",TargetRef:"SELECT orders",ResolutionStatus:"RESOLVED",LineNumber:5}},MaxDepth:6,MaxNodes:100},nil
}

func TestCodeGraphQueryRoutes(t *testing.T){
	gin.SetMode(gin.TestMode)
	service:=codegraph.NewService(codeGraphRepoStub{},codeGraphStoreStub{})
	router:=newTestRouter(Dependencies{CodeGraphService:service})

	snapshot:=httptest.NewRecorder()
	router.ServeHTTP(snapshot,httptest.NewRequest(http.MethodGet,
		"/api/v1/repositories/"+codeGraphRepositoryID+"/index?commit_sha="+codeGraphCommitSHA,nil))
	if snapshot.Code!=http.StatusOK{t.Fatalf("snapshot status %d: %s",snapshot.Code,snapshot.Body.String())}

	symbols:=httptest.NewRecorder()
	router.ServeHTTP(symbols,httptest.NewRequest(http.MethodGet,
		"/api/v1/repositories/"+codeGraphRepositoryID+"/symbols?commit_sha="+codeGraphCommitSHA+"&q=main&kind=function",nil))
	if symbols.Code!=http.StatusOK{t.Fatalf("symbols status %d: %s",symbols.Code,symbols.Body.String())}
	var symbolBody map[string]any
	if err:=json.Unmarshal(symbols.Body.Bytes(),&symbolBody);err!=nil{t.Fatal(err)}
	items:=symbolBody["items"].([]any)
	if items[0].(map[string]any)["symbol_key"]!="go:main.go:FUNCTION:main"{t.Fatalf("unexpected symbol payload: %#v",symbolBody)}

	edges:=httptest.NewRecorder()
	router.ServeHTTP(edges,httptest.NewRequest(http.MethodGet,
		"/api/v1/repositories/"+codeGraphRepositoryID+"/edges?commit_sha="+codeGraphCommitSHA+"&relation_type=CALLS&resolution_status=RESOLVED",nil))
	if edges.Code!=http.StatusOK{t.Fatalf("edges status %d: %s",edges.Code,edges.Body.String())}
	var edgeBody map[string]any
	if err:=json.Unmarshal(edges.Body.Bytes(),&edgeBody);err!=nil{t.Fatal(err)}
	edgeItems:=edgeBody["items"].([]any)
	if edgeItems[0].(map[string]any)["relation_type"]!="CALLS"{t.Fatalf("unexpected edge payload: %#v",edgeBody)}

	chain:=httptest.NewRecorder()
	router.ServeHTTP(chain,httptest.NewRequest(http.MethodGet,
		"/api/v1/repositories/"+codeGraphRepositoryID+"/call-chain?commit_sha="+codeGraphCommitSHA+"&symbol_key=go%3Amain.go%3AFUNCTION%3Amain",nil))
	if chain.Code!=http.StatusOK{t.Fatalf("call-chain status %d: %s",chain.Code,chain.Body.String())}
	var chainBody map[string]any
	if err:=json.Unmarshal(chain.Body.Bytes(),&chainBody);err!=nil{t.Fatal(err)}
	if chainBody["truncated"]!=false || len(chainBody["nodes"].([]any))!=2 {
		t.Fatalf("unexpected call-chain payload: %#v",chainBody)
	}
}

func TestCodeGraphRoutesRequireCommitSHA(t *testing.T){
	gin.SetMode(gin.TestMode)
	router:=newTestRouter(Dependencies{CodeGraphService:codegraph.NewService(codeGraphRepoStub{},codeGraphStoreStub{})})
	response:=httptest.NewRecorder()
	router.ServeHTTP(response,httptest.NewRequest(http.MethodGet,
		"/api/v1/repositories/"+codeGraphRepositoryID+"/index",nil))
	if response.Code!=http.StatusBadRequest{t.Fatalf("expected 400, got %d: %s",response.Code,response.Body.String())}
}
