package negativeknowledge

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

type fakeRepository struct { created CreateInput; invalidated InvalidateInput; listProject string }
func (f *fakeRepository) Create(_ context.Context,in CreateInput)(Record,error){f.created=in;return Record{ID:"a1a18888-122b-4c91-b2c5-7e4f2e7f4c11",ProjectID:in.ProjectID,Category:in.Category,Statement:in.Statement,EvidenceIDs:in.EvidenceIDs,Status:"ACTIVE"},nil}
func (f *fakeRepository) Invalidate(_ context.Context,in InvalidateInput)(Event,error){f.invalidated=in;return Event{EventType:"INVALIDATED"},nil}
func (f *fakeRepository) List(_ context.Context,project string,_,_ int)([]Record,error){f.listProject=project;return []Record{},nil}
func (f *fakeRepository) ListEvents(context.Context,string,string,int64,int)(Page,error){return Page{Items:[]Event{}},nil}

func TestCreateNormalizesAndDeduplicatesEvidence(t *testing.T){
	repo:=&fakeRepository{}
	service:=NewService(repo)
	record,err:=service.Create(context.Background(),CreateInput{
		ProjectID:"d9428888-122b-4c91-b2c5-7e4f2e7f4c11",
		Category:CategoryFalsePositive,
		Statement:"This branch is not responsible for the invoice mismatch.",
		EvidenceRationale:"This pinned log observation excludes the tested cache fallback for this exact request.",
		Scope:json.RawMessage(`{"service":"invoice"}`),
		EvidenceIDs:[]string{
			"c3c38888-122b-4c91-b2c5-7e4f2e7f4c33",
			"c3c38888-122b-4c91-b2c5-7e4f2e7f4c33",
		},
		InvalidationConditions:[]string{"The deployed commit changes.","The deployed commit changes."},
	})
	if err!=nil{t.Fatal(err)}
	if record.Status!="ACTIVE"||len(repo.created.EvidenceIDs)!=1||len(repo.created.InvalidationConditions)!=1{
		t.Fatalf("expected normalized, deduplicated record: %#v input=%#v",record,repo.created)
	}
	if string(repo.created.Scope)!=`{"service":"invoice"}`{t.Fatalf("scope was not canonicalized: %s",repo.created.Scope)}
}

func TestCreateRejectsUnscopedOrMalformedInputs(t *testing.T){
	service:=NewService(&fakeRepository{})
	_,err:=service.Create(context.Background(),CreateInput{
		ProjectID:"d9428888-122b-4c91-b2c5-7e4f2e7f4c11",
		Category:CategoryFalsePositive,
		Statement:"A sufficiently long statement with no supporting observation.",
		EvidenceRationale:"The linked observation does not support excluding this candidate.",
	})
	if !errors.Is(err,ErrInvalidInput){t.Fatalf("expected at least one evidence link, got %v",err)}
	_,err=service.Create(context.Background(),CreateInput{
		ProjectID:"d9428888-122b-4c91-b2c5-7e4f2e7f4c11",
		Category:CategoryFalsePositive,
		Statement:"short",
	})
	if !errors.Is(err,ErrInvalidInput){t.Fatalf("expected invalid input, got %v",err)}
	_,err=service.Create(context.Background(),CreateInput{
		ProjectID:"d9428888-122b-4c91-b2c5-7e4f2e7f4c11",
		Category:CategoryFalsePositive,
		Statement:strings.Repeat("x",10),
		EvidenceRationale:"This observation has enough text but will not support a negative finding.",
		Scope:json.RawMessage(`[]`),
	})
	if !errors.Is(err,ErrInvalidInput){t.Fatalf("expected object-only scope, got %v",err)}
	_,err=service.Create(context.Background(),CreateInput{
		ProjectID:"d9428888-122b-4c91-b2c5-7e4f2e7f4c11",
		Category:CategoryFalsePositive,
		Statement:"A sufficiently long negative finding.",
		EvidenceRationale:"The linked observation is intended to exclude this candidate path.",
		EvidenceIDs:[]string{"not-a-uuid"},
	})
	if !errors.Is(err,ErrInvalidInput){t.Fatalf("expected invalid evidence UUID, got %v",err)}
}
