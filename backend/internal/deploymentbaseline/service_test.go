package deploymentbaseline

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

type fakeStore struct { record Record; createInput CreateInput; listFilter ListFilter; list []Record; err error }
func (f *fakeStore) Create(_ context.Context, in CreateInput)(Record,error){f.createInput=in;return f.record,f.err}
func (f *fakeStore) List(_ context.Context, in ListFilter)([]Record,error){f.listFilter=in;return f.list,f.err}
func (f *fakeStore) Latest(context.Context,string,string,string)(Record,error){return f.record,f.err}

type fakeAncestry struct { statuses []string; calls int }
func(f *fakeAncestry) CheckAncestry(_ context.Context,_,_,_ string)(string,error){status:=f.statuses[f.calls];f.calls++;return status,nil}

const projectID="123e4567-e89b-12d3-a456-426614174000"
const repositoryID="123e4567-e89b-12d3-a456-426614174001"
const evidenceID="123e4567-e89b-12d3-a456-426614174002"
const baseSHA="aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
const candidateSHA="bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"

func TestCreateNormalizesAndRequiresEvidenceForOTel(t *testing.T){
	store:=&fakeStore{record:Record{ID:"baseline-id",CreatedAt:time.Now()}}
	service:=NewService(store,nil)
	_,err:=service.Create(context.Background(),CreateInput{
		ProjectID:projectID,RepositoryID:repositoryID,Environment:" Production ",DeploymentID:"deploy-7",
		CommitSHA:stringsUpper(baseSHA),SourceKind:SourceManualDeclaration,AttestationNote:"Recorded from the operator deployment record.",
	})
	if err!=nil{t.Fatalf("Create(): %v",err)}
	if store.createInput.Environment!="production"||store.createInput.CommitSHA!=baseSHA{t.Fatalf("input not normalized: %+v",store.createInput)}
	_,err=service.Create(context.Background(),CreateInput{
		ProjectID:projectID,RepositoryID:repositoryID,Environment:"prod",DeploymentID:"deploy-7",
		CommitSHA:baseSHA,SourceKind:SourceOTelReported,AttestationNote:"Observed in telemetry metadata.",
	})
	if !errors.Is(err,ErrInvalidInput){t.Fatalf("missing OTel evidence: %v",err)}
	_,err=service.Create(context.Background(),CreateInput{
		ProjectID:projectID,RepositoryID:repositoryID,Environment:"prod",DeploymentID:"deploy-7",
		CommitSHA:baseSHA,SourceKind:SourceOTelReported,EvidenceID:evidenceID,AttestationNote:"Observed in telemetry metadata.",
	})
	if err!=nil{t.Fatalf("valid OTel input: %v",err)}
}

func TestCompareClassifiesCommitAncestryButRetainsUnverifiedBaseline(t *testing.T){
	store:=&fakeStore{record:Record{CommitSHA:baseSHA,TrustStatus:"ANONYMOUS_DECLARATION"}}
	ancestry:=&fakeAncestry{statuses:[]string{"ANCESTOR","NOT_ANCESTOR"}}
	service:=NewService(store,ancestry)
	result,err:=service.Compare(context.Background(),CompareInput{ProjectID:projectID,RepositoryID:repositoryID,Environment:"prod",CommitSHA:candidateSHA})
	if err!=nil{t.Fatalf("Compare(): %v",err)}
	if result.VersionRelation!="CANDIDATE_DESCENDS_FROM_BASELINE"{t.Fatalf("relation=%s",result.VersionRelation)}
	if result.Baseline.TrustStatus!="ANONYMOUS_DECLARATION"{t.Fatalf("baseline trust was overstated: %+v",result.Baseline)}
	if ancestry.calls!=2{t.Fatalf("expected two ancestry checks, got %d",ancestry.calls)}
}

func TestCompareWithoutVerifierReturnsUnknownNotFailure(t *testing.T){
	service:=NewService(&fakeStore{record:Record{CommitSHA:baseSHA}},nil)
	result,err:=service.Compare(context.Background(),CompareInput{ProjectID:projectID,RepositoryID:repositoryID,Environment:"prod",CommitSHA:candidateSHA})
	if err!=nil{t.Fatalf("Compare(): %v",err)}
	if result.VersionRelation!="ANCESTRY_UNAVAILABLE"{t.Fatalf("relation=%s",result.VersionRelation)}
}

func TestCompareRejectsInvalidCommit(t *testing.T){
	service:=NewService(&fakeStore{},nil)
	_,err:=service.Compare(context.Background(),CompareInput{ProjectID:projectID,RepositoryID:repositoryID,Environment:"prod",CommitSHA:"HEAD"})
	if !errors.Is(err,ErrInvalidInput){t.Fatalf("Compare(): %v",err)}
}

func stringsUpper(value string)string{return strings.ToUpper(value)}
