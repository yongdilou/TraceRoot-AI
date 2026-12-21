package policy

import "testing"

func TestValidateGitArgs(t *testing.T) {
	if err := ValidateGitArgs([]string{"show", "--stat", "abc123"}); err != nil {
		t.Fatalf("safe read command rejected: %v", err)
	}
	for _, args := range [][]string{
		{"push", "origin", "main"},
		{"fetch", "origin"},
		{"show", "--exec=/tmp/payload"},
		{"merge-base", "--exec=/tmp/payload"},
		{"log", "--format=%H\nmalicious"},
	} {
		if err := ValidateGitArgs(args); err == nil {
			t.Fatalf("expected rejection for %#v", args)
		}
	}
}
