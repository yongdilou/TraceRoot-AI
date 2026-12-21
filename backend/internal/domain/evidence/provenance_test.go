package evidence

import (
	"errors"
	"reflect"
	"testing"
	"time"
)

func TestHashContentIsStable(t *testing.T) {
	a := HashContent([]byte("captured evidence"))
	b := HashContent([]byte("captured evidence"))
	if a != b || len(a) != 64 {
		t.Fatalf("unexpected hash values: %q %q", a, b)
	}
}

func TestTaintPropagatesWithoutLosingParentLabels(t *testing.T) {
	got := PropagateTaint([]string{"untrusted_repository", "user_input"}, []string{"user_input", "model_derived"})
	want := []string{"model_derived", "untrusted_repository", "user_input"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestBuildDerivedProvenanceInheritsAllParentTaint(t *testing.T) {
	when := time.Date(2026, 12, 21, 3, 0, 0, 0, time.FixedZone("UTC+1", 3600))
	got, err := BuildDerivedProvenance(
		"evidence://derived/summary-1",
		[]ParentEvidence{
			{ID:"parent-b", TaintLabels:[]string{"untrusted_runtime_log", "external_source"}},
			{ID:"parent-a", TaintLabels:[]string{"user_input", "external_source"}},
		},
		Transformation{Kind:"llm_summary",Version:"v2",OccurredAt:when},
		"model_generated",
	)
	if err != nil { t.Fatal(err) }
	wantLabels:=[]string{"derived_artifact","external_source","model_generated","untrusted_runtime_log","user_input"}
	if !reflect.DeepEqual(got.TaintLabels,wantLabels) { t.Fatalf("labels=%v want=%v",got.TaintLabels,wantLabels) }
	if !reflect.DeepEqual(got.ParentEvidenceIDs,[]string{"parent-a","parent-b"}) { t.Fatalf("parent ids=%v",got.ParentEvidenceIDs) }
	if got.SourceType!="DERIVED"||got.Transformations[0].Kind!="LLM_SUMMARY" { t.Fatalf("unexpected provenance: %#v",got) }
	if !got.CollectedAt.Equal(when.UTC()) { t.Fatalf("timestamp not normalized to UTC: %s",got.CollectedAt) }
}

func TestBuildDerivedProvenanceRejectsMissingOrDuplicateParents(t *testing.T) {
	transformation:=Transformation{Kind:"SUMMARY",Version:"1"}
	_,err:=BuildDerivedProvenance("derived://one",nil,transformation)
	if !errors.Is(err,ErrInvalidDerivation) { t.Fatalf("expected missing-parent rejection, got %v",err) }
	_,err=BuildDerivedProvenance("derived://one",[]ParentEvidence{{ID:"same"},{ID:"same"}},transformation)
	if !errors.Is(err,ErrInvalidDerivation) { t.Fatalf("expected duplicate-parent rejection, got %v",err) }
}
