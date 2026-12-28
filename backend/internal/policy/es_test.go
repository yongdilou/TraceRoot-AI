package policy

import (
	"errors"
	"testing"
)

func TestValidateRequestReadOnlyAllowlist(t *testing.T) {
	p := ESQueryPolicy{AllowedIndexPatterns: []string{"app-logs-*"}}
	tests := []struct {
		name, method, path string
		wantErr bool
	}{
		{"search", "POST", "/app-logs-prod/_search", false},
		{"count", "GET", "/app-logs-prod/_count", false},
		{"mapping", "GET", "/app-logs-prod/_mapping", false},
		{"update", "POST", "/app-logs-prod/_update", true},
		{"bulk", "POST", "/app-logs-prod/_bulk", true},
		{"delete", "DELETE", "/app-logs-prod/_doc/1", true},
		{"unlisted index", "POST", "/secret/_search", true},
		{"all indices", "POST", "/*/_search", true},
		{"absolute URL", "POST", "http://evil.test/app-logs-prod/_search", true},
		{"path traversal", "GET", "/app-logs-prod/../_search", true},
		{"mapping mutation", "PUT", "/app-logs-prod/_mapping", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := p.ValidateRequest(tt.method, tt.path)
			if tt.wantErr && !errors.Is(err, ErrForbidden) {
				t.Fatalf("expected ErrForbidden, got %v", err)
			}
			if !tt.wantErr && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestValidateSearchBodyBlocksScripts(t *testing.T) {
	p := ESQueryPolicy{MaxBodyBytes: 1024}
	if err := p.ValidateSearchBody([]byte(`{"query":{"match":{"message":"timeout"}}}`)); err != nil {
		t.Fatalf("safe query rejected: %v", err)
	}
	for _, body := range []string{
		`{"script_fields":{"x":{"script":"return 1"}}}`,
		`{"runtime_mappings":{"x":{"type":"keyword","script":"emit('a')"}}}`,
		`{"query":{"script_score":{"query":{"match_all":{}}}}}`,
	} {
		if err := p.ValidateSearchBody([]byte(body)); !errors.Is(err, ErrForbidden) {
			t.Fatalf("expected forbidden query, got %v", err)
		}
	}
}

func TestValidateSearchBodyEnforcesSize(t *testing.T) {
	p := ESQueryPolicy{MaxBodyBytes: 5}
	if err := p.ValidateSearchBody([]byte(`{"a":1}`)); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected size rejection, got %v", err)
	}
}
