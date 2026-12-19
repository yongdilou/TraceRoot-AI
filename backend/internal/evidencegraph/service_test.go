package evidencegraph

import (
	"context"
	"errors"
	"testing"
)

type fakeRepository struct { project string; limit int; nodes []Node; edges []Edge; truncated bool }
func (f *fakeRepository) ListContradictions(_ context.Context,project string,limit int)([]Node,[]Edge,bool,error){
	f.project,f.limit=project,limit
	return f.nodes,f.edges,f.truncated,nil
}
func TestBuildReturnsExplicitContradictionsAndSemantics(t *testing.T){
	repo:=&fakeRepository{nodes:[]Node{{ID:"claim-1",Kind:"CLAIM"}},edges:[]Edge{{ID:"edge-1",RelationType:"CLAIM_EVIDENCE_CONTRADICTS"}},truncated:true}
	service:=NewService(repo)
	graph,err:=service.Build(context.Background(),"d9428888-122b-4c91-b2c5-7e4f2e7f4c11",45)
	if err!=nil{t.Fatal(err)}
	if repo.limit!=45||!graph.Truncated||len(graph.Edges)!=1||len(graph.Semantics)==0{t.Fatalf("unexpected graph: %#v",graph)}
}
func TestBuildRejectsInvalidProjectAndLimit(t *testing.T){
	service:=NewService(&fakeRepository{})
	if _,err:=service.Build(context.Background(),"invalid",20);!errors.Is(err,ErrInvalidInput){t.Fatalf("expected invalid project, got %v",err)}
	if _,err:=service.Build(context.Background(),"d9428888-122b-4c91-b2c5-7e4f2e7f4c11",501);!errors.Is(err,ErrInvalidInput){t.Fatalf("expected invalid limit, got %v",err)}
}
