package evidence

import (
	"reflect"
	"testing"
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
