package investigation

import (
	"encoding/json"
	"testing"
)

func TestCreateHypothesisInputNormalizesAndBounds(t *testing.T) {
	in:=CreateHypothesisInput{InvestigationID:"a1a18888-122b-4c91-b2c5-7e4f2e7f4c11",
		Statement:"  Empty IDs remove the expected query filter. ",Rationale:"Observed from the commit-pinned repository code.",
		ExpectedEvidence:[]string{"  Query builder omits the ID predicate. "},
		FalsificationConditions:[]string{"An upstream mandatory filter still constrains the result."},
		Alternatives:[]string{"The caller always supplies a non-empty ID set."},CreatedByType:" human ",CreatedBy:"reviewer-1"}
	got,err:=in.NormalizeAndValidate();if err!=nil{t.Fatal(err)}
	if got.Statement!="Empty IDs remove the expected query filter."||got.ExpectedEvidence[0]!="Query builder omits the ID predicate."{t.Fatalf("input was not normalized: %#v",got)}
}
func TestCreateHypothesisRejectsEmptyFalsificationEntries(t *testing.T){
	in:=CreateHypothesisInput{InvestigationID:"a1a18888-122b-4c91-b2c5-7e4f2e7f4c11",Statement:"candidate",CreatedByType:"AGENT",FalsificationConditions:[]string{" "}}
	if _,err:=in.NormalizeAndValidate();err==nil{t.Fatal("expected empty condition rejection")}
}
func TestCreateHypothesisRejectsUnknownActorAndOversizedLists(t *testing.T){
	base:=CreateHypothesisInput{InvestigationID:"a1a18888-122b-4c91-b2c5-7e4f2e7f4c11",Statement:"candidate",CreatedByType:"MODEL"}
	if _,err:=base.NormalizeAndValidate();err==nil{t.Fatal("expected unsupported actor rejection")}
	base.CreatedByType="AGENT";base.ExpectedEvidence=make([]string,21);for i:=range base.ExpectedEvidence{base.ExpectedEvidence[i]="evidence"}
	if _,err:=base.NormalizeAndValidate();err==nil{t.Fatal("expected list bound rejection")}
}
func TestCreateTestInputRequiresStructuredObject(t *testing.T){
	base:=CreateTestInput{HypothesisID:"a1a18888-122b-4c91-b2c5-7e4f2e7f4c11",TestKey:"counterexample-1",TestKind:"source_inspection",Proposition:"Inspect caller filters.",PerformedByType:"HUMAN"}
	got,err:=base.NormalizeAndValidate();if err!=nil{t.Fatal(err)}
	if string(got.Method)!="{}"{t.Fatalf("expected empty object default, got %s",got.Method)}
	base.Method=json.RawMessage(`[]`);if _,err:=base.NormalizeAndValidate();err==nil{t.Fatal("expected object-only method validation")}
}
func TestAttachEvidenceInputRequiresTypedEvidenceRelationship(t *testing.T){
	base:=AttachEvidenceInput{HypothesisID:"b1a18888-122b-4c91-b2c5-7e4f2e7f4c11",
		EvidenceID:"e1a18888-122b-4c91-b2c5-7e4f2e7f4c11",RelationType:EvidenceContradicts,
		Rationale:"Observed result contradicts the proposed explanation.",AssessedByType:"HUMAN",AssessedBy:"reviewer",AssessmentVersion:"v1"}
	got,err:=base.NormalizeAndValidate();if err!=nil{t.Fatal(err)}
	if got.RelationType!=EvidenceContradicts{t.Fatalf("unexpected relation: %s",got.RelationType)}
	base.RelationType="APPROVES"
	if _,err:=base.NormalizeAndValidate();err==nil{t.Fatal("expected unknown relation rejection")}
}
func TestRecordTestResultRequiresFinalStateAndUniqueEvidence(t *testing.T){
	base:=RecordTestResultInput{TestID:"c1a18888-122b-4c91-b2c5-7e4f2e7f4c11",Status:TestInconclusive,
		Summary:"Evidence is incomplete.",EvidenceIDs:[]string{"e1a18888-122b-4c91-b2c5-7e4f2e7f4c11"},
		PerformedByType:"HUMAN",PerformedBy:"reviewer"}
	got,err:=base.NormalizeAndValidate();if err!=nil{t.Fatal(err)}
	if got.Status!=TestInconclusive{t.Fatalf("unexpected test status: %s",got.Status)}
	base.EvidenceIDs=append(base.EvidenceIDs,base.EvidenceIDs[0])
	if _,err:=base.NormalizeAndValidate();err==nil{t.Fatal("expected duplicate evidence rejection")}
	base.EvidenceIDs=nil;base.Status=TestNotRun
	if _,err:=base.NormalizeAndValidate();err==nil{t.Fatal("NOT_RUN is not a recorded test result")}
}
