package sourceindex

import (
	"context"
	"errors"
	"testing"
	"strings"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/codeindex"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/gitreadonly"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/repository"
)

const (
	testRepositoryID = "e9428888-122b-4c91-b2c5-7e4f2e7f4c11"
	testProjectID = "d9428888-122b-4c91-b2c5-7e4f2e7f4c11"
	testCommit = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
)

type repositoryStub struct { item repository.Repository; err error }
func (s repositoryStub) GetByID(context.Context, string) (repository.Repository,error) { return s.item,s.err }

type treeStub struct { tree gitreadonly.TreeSnapshot; err error; maxEntries int }
func (s *treeStub) ListFiles(_ context.Context, repositoryID, commitSHA string, maxEntries int) (gitreadonly.TreeSnapshot,error) {
	s.maxEntries=maxEntries
	return s.tree,s.err
}

type fileStub struct { snapshots map[string]gitreadonly.FileSnapshot; calls int }
func (s *fileStub) ReadFile(_ context.Context, repositoryID, commitSHA,filePath string) (gitreadonly.FileSnapshot,error) {
	s.calls++
	value,ok:=s.snapshots[filePath]
	if !ok{return gitreadonly.FileSnapshot{},errors.New("missing file")}
	return value,nil
}

type recorderStub struct { result codeindex.Result; repositoryID,commitSHA,treeSHA string; calls int }
func (s *recorderStub) CreateCodeIndex(_ context.Context, repositoryID,commitSHA,treeSHA string,result codeindex.Result)(string,error){
	s.repositoryID,s.commitSHA,s.treeSHA=repositoryID,commitSHA,treeSHA
	s.result=result;s.calls++
	return "snapshot-id-1",nil
}

func TestIndexCreatesCommitScopedStructuralIndex(t *testing.T) {
	tree:=&treeStub{tree:gitreadonly.TreeSnapshot{
		RepositoryID:testRepositoryID,CommitSHA:testCommit,TreeSHA:"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
		Paths:[]string{"README.md","go.mod","internal/handler.go","web/src/App.vue","assets/logo.png"},
	}}
	files:=&fileStub{snapshots:map[string]gitreadonly.FileSnapshot{
		"go.mod":{RepositoryID:testRepositoryID,CommitSHA:testCommit,Path:"go.mod",Content:[]byte("module example.com/project\n\ngo 1.24.0\n")},
		"internal/handler.go":{RepositoryID:testRepositoryID,CommitSHA:testCommit,Path:"internal/handler.go",BlobSHA:"cccccccccccccccccccccccccccccccccccccccc",ContentSHA256:"hash-go",Content:[]byte("package handler\nfunc Serve() { helper() }\nfunc helper() {}\n")},
		"web/src/App.vue":{RepositoryID:testRepositoryID,CommitSHA:testCommit,Path:"web/src/App.vue",BlobSHA:"dddddddddddddddddddddddddddddddddddddddd",ContentSHA256:"hash-vue",Content:[]byte("<template/>\n<script setup>\nfunction load() {}\n</script>")},
	}}
	recorder:=&recorderStub{}
	service:=NewService(
		repositoryStub{item:repository.Repository{ID:testRepositoryID,ProjectID:testProjectID,AccessMode:"READ_ONLY"}},
		tree,files,recorder,
	)
	response,err:=service.Index(context.Background(),testRepositoryID,testCommit,10)
	if err!=nil{t.Fatal(err)}
	if response.SnapshotID!="snapshot-id-1"||response.Status!="INDEXED"||response.FilesFound!=2||response.FilesIndexed!=2{
		t.Fatalf("unexpected response: %#v",response)
	}
	if response.Symbols<5||response.Edges==0{t.Fatalf("index is unexpectedly empty: %#v",response)}
	if response.TypeCheckedPackages!=1{t.Fatalf("expected one Go package type-checked, got %#v",response)}
	if recorder.calls!=1||recorder.repositoryID!=testRepositoryID||recorder.commitSHA!=testCommit||recorder.treeSHA!=tree.tree.TreeSHA{
		t.Fatalf("index was not persisted against exact commit: %#v",recorder)
	}
	if tree.maxEntries!=1000{t.Fatalf("tree listing must remain bounded to 1000 entries, got %d",tree.maxEntries)}
}

func TestIndexMarksTreeTruncationAsPartial(t *testing.T) {
	tree:=&treeStub{tree:gitreadonly.TreeSnapshot{
		RepositoryID:testRepositoryID,CommitSHA:testCommit,TreeSHA:"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
		Paths:[]string{"go.mod","main.go"},Truncated:true,
	}}
	files:=&fileStub{snapshots:map[string]gitreadonly.FileSnapshot{
		"go.mod":{RepositoryID:testRepositoryID,CommitSHA:testCommit,Path:"go.mod",Content:[]byte("module example.com/project\n\ngo 1.24.0\n")},
		"main.go":{RepositoryID:testRepositoryID,CommitSHA:testCommit,Path:"main.go",BlobSHA:"cccccccccccccccccccccccccccccccccccccccc",ContentSHA256:"hash",Content:[]byte("package main\n")},
	}}
	recorder:=&recorderStub{}
	service:=NewService(repositoryStub{item:repository.Repository{ID:testRepositoryID,ProjectID:testProjectID,AccessMode:"READ_ONLY"}},tree,files,recorder)
	response,err:=service.Index(context.Background(),testRepositoryID,testCommit,10)
	if err!=nil{t.Fatal(err)}
	if response.Status!="PARTIAL"||!response.Truncated{t.Fatalf("expected partial index: %#v",response)}
	if response.TypeCheckedPackages!=0{t.Fatalf("incomplete snapshots must skip Go type checking: %#v",response)}
	foundGuard:=false
	for _,warning:=range response.Warnings{if strings.Contains(warning,"type-aware call resolution skipped"){foundGuard=true}}
	if !foundGuard{t.Fatalf("expected explicit skipped-type-check warning: %#v",response.Warnings)}
}

func TestIndexRejectsUnsafeLimitsAndNonReadOnlyRepository(t *testing.T) {
	readonly:=&treeStub{}
	files:=&fileStub{}
	recorder:=&recorderStub{}
	service:=NewService(repositoryStub{item:repository.Repository{ID:testRepositoryID,ProjectID:testProjectID,AccessMode:"WRITE"}},readonly,files,recorder)
	if _,err:=service.Index(context.Background(),testRepositoryID,testCommit,10);!errors.Is(err,ErrInvalid){
		t.Fatalf("expected write access mode rejection, got %v",err)
	}
	service=NewService(repositoryStub{item:repository.Repository{ID:testRepositoryID,ProjectID:testProjectID,AccessMode:"READ_ONLY"}},readonly,files,recorder)
	if _,err:=service.Index(context.Background(),testRepositoryID,testCommit,1001);!errors.Is(err,ErrInvalid){
		t.Fatalf("expected max file limit rejection, got %v",err)
	}
}


func TestIndexIncludesProtoContracts(t *testing.T) {
	tree := &treeStub{tree: gitreadonly.TreeSnapshot{
		RepositoryID: testRepositoryID, CommitSHA: testCommit,
		TreeSHA: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
		Paths: []string{"README.md", "api/orders.proto"},
	}}
	reader := &fileStub{snapshots: map[string]gitreadonly.FileSnapshot{
		"api/orders.proto": {
			RepositoryID: testRepositoryID, CommitSHA: testCommit, Path: "api/orders.proto",
			BlobSHA: "cccccccccccccccccccccccccccccccccccccccc", ContentSHA256: "proto-hash",
			Content: []byte("syntax = \"proto3\"; package demo; service Orders { rpc Get(GetRequest) returns (GetResponse); } message GetRequest {} message GetResponse {}"),
		},
	}}
	recorder := &recorderStub{}
	service := NewService(repositoryStub{item: repository.Repository{ID:testRepositoryID, ProjectID:testProjectID, AccessMode:"READ_ONLY"}}, tree, reader, recorder)
	response, err := service.Index(context.Background(), testRepositoryID, testCommit, 10)
	if err != nil { t.Fatal(err) }
	if response.FilesFound != 1 || response.FilesIndexed != 1 || response.Symbols < 4 {
		t.Fatalf("proto contract was not indexed: %#v", response)
	}
	found := false
	for _, sym := range recorder.result.Symbols { if sym.Kind == "PROTO_RPC" && sym.Name == "Get" { found = true } }
	if !found { t.Fatalf("expected RPC symbol in index: %#v", recorder.result.Symbols) }
}
