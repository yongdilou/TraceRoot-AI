package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/negativeknowledge"
)

type fakeNegativeKnowledgeRepository struct { created negativeknowledge.CreateInput; invalidated negativeknowledge.InvalidateInput }
func (f *fakeNegativeKnowledgeRepository) Create(_ context.Context,in negativeknowledge.CreateInput)(negativeknowledge.Record,error){
	f.created=in
	return negativeknowledge.Record{ID:"a1a18888-122b-4c91-b2c5-7e4f2e7f4c11",ProjectID:in.ProjectID,Category:in.Category,Statement:in.Statement,Status:"ACTIVE"},nil
}
func (f *fakeNegativeKnowledgeRepository) Invalidate(_ context.Context,in negativeknowledge.InvalidateInput)(negativeknowledge.Event,error){
	f.invalidated=in
	return negativeknowledge.Event{EventType:"INVALIDATED",NegativeKnowledgeID:in.RecordID},nil
}
func (f *fakeNegativeKnowledgeRepository) List(context.Context,string,int,int)([]negativeknowledge.Record,error){return []negativeknowledge.Record{},nil}
func (f *fakeNegativeKnowledgeRepository) ListEvents(context.Context,string,string,int64,int)(negativeknowledge.Page,error){return negativeknowledge.Page{Items:[]negativeknowledge.Event{}},nil}

func TestNegativeKnowledgeRoutesCreateAndInvalidate(t *testing.T){
	gin.SetMode(gin.TestMode)
	repo:=&fakeNegativeKnowledgeRepository{}
	router:=newTestRouter(Dependencies{NegativeKnowledgeService:negativeknowledge.NewService(repo)})
	projectID:="d9428888-122b-4c91-b2c5-7e4f2e7f4c11"
	recordID:="a1a18888-122b-4c91-b2c5-7e4f2e7f4c11"
	body:=`{"category":"FALSE_POSITIVE","statement":"The cache fallback is not responsible for this mismatch.","scope":{"service":"invoice"},"evidence_ids":["c3c38888-122b-4c91-b2c5-7e4f2e7f4c33"],"evidence_rationale":"This pinned trace shows the request bypassed the candidate branch.","invalidation_conditions":["A new deployed commit changes the branch."]}`
	rec:=httptest.NewRecorder()
	req:=httptest.NewRequest(http.MethodPost,"/api/v1/projects/"+projectID+"/negative-knowledge",strings.NewReader(body))
	router.ServeHTTP(rec,req)
	if rec.Code!=http.StatusCreated{t.Fatalf("expected create 201, got %d: %s",rec.Code,rec.Body.String())}
	if repo.created.Category!=negativeknowledge.CategoryFalsePositive||len(repo.created.EvidenceIDs)!=1{t.Fatalf("request was not mapped: %#v",repo.created)}

	rec=httptest.NewRecorder()
	req=httptest.NewRequest(http.MethodPost,"/api/v1/projects/"+projectID+"/negative-knowledge/"+recordID+"/invalidate",strings.NewReader(`{"reason":"The source changed and this exclusion is no longer safe to reuse."}`))
	router.ServeHTTP(rec,req)
	if rec.Code!=http.StatusCreated||repo.invalidated.RecordID!=recordID{t.Fatalf("expected invalidation event, got %d: %s",rec.Code,rec.Body.String())}
}

func TestNegativeKnowledgeRoutesAreCapabilityGated(t *testing.T){
	gin.SetMode(gin.TestMode)
	router:=newTestRouter(Dependencies{})
	rec:=httptest.NewRecorder()
	req:=httptest.NewRequest(http.MethodGet,"/api/v1/projects/d9428888-122b-4c91-b2c5-7e4f2e7f4c11/negative-knowledge",nil)
	router.ServeHTTP(rec,req)
	if rec.Code!=http.StatusNotFound{t.Fatalf("route should not be registered, got %d",rec.Code)}
}
