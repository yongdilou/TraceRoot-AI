package codegraph

import (
	"context"
	"errors"
	"testing"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/repository"
)

const (
	repoID = "e9428888-122b-4c91-b2c5-7e4f2e7f4c11"
	commitID = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
)

type repoLookupStub struct { item repository.Repository; err error }
func (s repoLookupStub) GetByID(context.Context,string)(repository.Repository,error){return s.item,s.err}

type storeStub struct { summary SnapshotSummary; symbols []Symbol; edges []Edge; chain CallChain; err error; gotKind,gotRelation,gotResolution string; gotSymbolKey string; gotDepth,gotNodes int }
func (s *storeStub) GetSnapshotSummary(context.Context,string,string)(SnapshotSummary,error){return s.summary,s.err}
func (s *storeStub) ListSymbols(_ context.Context,_,_,_,kind string,limit,offset int)([]Symbol,int,error){s.gotKind=kind;return s.symbols,len(s.symbols),s.err}
func (s *storeStub) ListEdges(_ context.Context,_,_,relation,resolution string,limit,offset int)([]Edge,int,error){s.gotRelation,s.gotResolution=relation,resolution;return s.edges,len(s.edges),s.err}
func (s *storeStub) TraceCallChain(_ context.Context,_,_,symbolKey string,depth,nodes int)(CallChain,error){
	s.gotSymbolKey,s.gotDepth,s.gotNodes=symbolKey,depth,nodes
	return s.chain,s.err
}

func TestGetSnapshotRequiresFullCommitAndRegisteredRepository(t *testing.T){
	store:=&storeStub{summary:SnapshotSummary{SnapshotID:"snapshot-1",CommitSHA:commitID}}
	service:=NewService(repoLookupStub{item:repository.Repository{ID:repoID}},store)
	got,err:=service.GetSnapshot(context.Background(),repoID,commitID)
	if err!=nil{t.Fatal(err)}
	if got.SnapshotID!="snapshot-1"{t.Fatalf("unexpected summary: %#v",got)}
	if _,err:=service.GetSnapshot(context.Background(),repoID,"main");!errors.Is(err,ErrInvalidQuery){
		t.Fatalf("expected symbolic ref rejection, got %v",err)
	}
}

func TestFindSymbolsNormalizesKindAndBoundsPagination(t *testing.T){
	store:=&storeStub{symbols:[]Symbol{{Name:"CreateOrder",Kind:"FUNCTION"}}}
	service:=NewService(repoLookupStub{item:repository.Repository{ID:repoID}},store)
	page,err:=service.FindSymbols(context.Background(),repoID,commitID,"order","function",20,0)
	if err!=nil{t.Fatal(err)}
	if page.Total!=1||store.gotKind!="FUNCTION"{t.Fatalf("unexpected symbol query: %#v / %q",page,store.gotKind)}
	if _,err:=service.FindSymbols(context.Background(),repoID,commitID,"","",101,0);!errors.Is(err,ErrInvalidQuery){
		t.Fatalf("expected page limit rejection, got %v",err)
	}
}

func TestFindEdgesAllowsOnlyKnownRelationsAndResolutions(t *testing.T){
	store:=&storeStub{edges:[]Edge{{RelationType:"CALLS"}}}
	service:=NewService(repoLookupStub{item:repository.Repository{ID:repoID}},store)
	_,err:=service.FindEdges(context.Background(),repoID,commitID,"calls","unresolved",25,0)
	if err!=nil{t.Fatal(err)}
	if store.gotRelation!="CALLS"||store.gotResolution!="UNRESOLVED"{t.Fatalf("filters not normalized: %#v",store)}
	if _,err:=service.FindEdges(context.Background(),repoID,commitID,"route_handles","resolved",25,0);err!=nil{
		t.Fatalf("expected ROUTE_HANDLES relation to be queryable, got %v",err)
	}
	if _,err:=service.FindEdges(context.Background(),repoID,commitID,"calls_api","",25,0);err!=nil{
		t.Fatalf("expected CALLS_API relation to be queryable, got %v",err)
	}
	if _,err:=service.FindEdges(context.Background(),repoID,commitID,"matches_route","",25,0);err!=nil{
		t.Fatalf("expected MATCHES_ROUTE relation to be queryable, got %v",err)
	}
	if _,err:=service.FindEdges(context.Background(),repoID,commitID,"executes_sql","",25,0);err!=nil{
		t.Fatalf("expected EXECUTES_SQL relation to be queryable, got %v",err)
	}
	for _, relation := range []string{"declares_proto_rpc","rpc_request","rpc_response","imports_proto","declares_grpc_client_rpc","declares_grpc_server_rpc","routes_to_component","declares_api_call", "calls_frontend_function", "declares_function", "calls_frontend_function"} {
		if _, err := service.FindEdges(context.Background(),repoID,commitID,relation,"",25,0); err != nil {
			t.Fatalf("expected %s relation to be queryable, got %v", relation, err)
		}
	}
	if _,err:=service.FindEdges(context.Background(),repoID,commitID,"DELETE","",25,0);!errors.Is(err,ErrInvalidQuery){
		t.Fatalf("expected relation whitelist rejection, got %v",err)
	}
}

func TestTraceCallChainValidatesBoundsAndNormalizesInputs(t *testing.T) {
	store := &storeStub{chain: CallChain{Root: Symbol{Key: "handler"}}}
	service := NewService(repoLookupStub{item: repository.Repository{ID: repoID}}, store)
	_, err := service.TraceCallChain(context.Background(), repoID, commitID, " handler-key ", 6, 100)
	if err != nil { t.Fatal(err) }
	if store.gotSymbolKey != "handler-key" || store.gotDepth != 6 || store.gotNodes != 100 {
		t.Fatalf("unexpected call-chain store arguments: %#v", store)
	}
	if _, err := service.TraceCallChain(context.Background(), repoID, commitID, "handler", 13, 100); !errors.Is(err, ErrInvalidQuery) {
		t.Fatalf("expected depth limit validation, got %v", err)
	}
	if _, err := service.TraceCallChain(context.Background(), repoID, commitID, "handler", 6, 201); !errors.Is(err, ErrInvalidQuery) {
		t.Fatalf("expected node limit validation, got %v", err)
	}
	if _, err := service.TraceCallChain(context.Background(), repoID, "main", "handler", 6, 100); !errors.Is(err, ErrInvalidQuery) {
		t.Fatalf("expected full SHA validation, got %v", err)
	}
}
