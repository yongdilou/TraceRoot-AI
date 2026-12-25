package policy

import (
	"errors"
	"testing"
)

func TestValidateRequestRejectsEncodedPathBypass(t *testing.T) {
	p := ESQueryPolicy{AllowedIndexPatterns: []string{"app-logs-*"}}
	tests := []struct {
		name, method, path string
	}{
		{"encoded slash", "POST", "/app-logs-prod%2f_update"},
		{"encoded underscore operation", "POST", "/app-logs-prod/%5fupdate"},
		{"encoded dot segment", "POST", "/app-logs-prod/%2e%2e/_search"},
		{"encoded backslash", "POST", "/app-logs-prod%5c_update"},
		{"double slash", "POST", "/app-logs-prod//_search"},
		{"encoded separator before search", "POST", "/app-logs-prod%2F_search"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := p.ValidateRequest(tt.method, tt.path)
			if !errors.Is(err, ErrForbidden) {
				t.Fatalf("expected ErrForbidden, got %v", err)
			}
		})
	}
}

func TestValidateRequestStillAcceptsPlainReadOnlyPaths(t *testing.T) {
	p := ESQueryPolicy{AllowedIndexPatterns: []string{"app-logs-*"}}
	for _, endpoint := range []struct{ method, path string }{
		{"POST", "/app-logs-prod/_search"},
		{"GET", "/app-logs-prod/_count"},
		{"GET", "/app-logs-prod/_mapping"},
	} {
		if err := p.ValidateRequest(endpoint.method, endpoint.path); err != nil {
			t.Fatalf("%s %s rejected: %v", endpoint.method, endpoint.path, err)
		}
	}
}
