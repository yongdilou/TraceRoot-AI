package policy

import (
	"errors"
	"testing"
)

func TestValidateRequestRequiresOneConcreteIndexAndSupportedEndpoint(t *testing.T) {
	p := ESQueryPolicy{AllowedIndexPatterns: []string{"app-logs-*"}}
	invalid := []struct {
		name string
		method string
		path string
	}{
		{name: "wildcard index", method: "POST", path: "/app-logs-*/_search"},
		{name: "multiple indices", method: "POST", path: "/app-logs-a,app-logs-b/_search"},
		{name: "encoded route", method: "POST", path: "/app-logs-prod/%5Fsearch"},
		{name: "multi search is not exposed", method: "POST", path: "/app-logs-prod/_msearch"},
		{name: "scroll query parameter", method: "GET", path: "/app-logs-prod/_search?scroll=1m"},
		{name: "unknown endpoint", method: "POST", path: "/app-logs-prod/_delete_by_query"},
	}
	for _, tt := range invalid {
		t.Run(tt.name, func(t *testing.T) {
			if err := p.ValidateRequest(tt.method, tt.path); !errors.Is(err, ErrForbidden) {
				t.Fatalf("expected ErrForbidden, got %v", err)
			}
		})
	}
}

func TestValidateSearchBodyBoundsResultWindow(t *testing.T) {
	p := ESQueryPolicy{}
	valid := []string{
		"{\"query\":{\"match_all\":{}}}",
		"{\"size\":100,\"from\":900,\"query\":{\"match_all\":{}}}",
		"{\"size\":0,\"aggs\":{\"by_status\":{\"terms\":{\"field\":\"status.keyword\"}}}}",
	}
	for _, body := range valid {
		if err := p.ValidateSearchBody([]byte(body)); err != nil {
			t.Fatalf("valid bounded query rejected: %s: %v", body, err)
		}
	}

	invalid := []struct {
		name string
		body string
	}{
		{name: "oversized page", body: "{\"size\":101}"},
		{name: "result window exceeded", body: "{\"size\":100,\"from\":901}"},
		{name: "negative offset", body: "{\"from\":-1}"},
		{name: "string size", body: "{\"size\":\"100\"}"},
		{name: "fractional size", body: "{\"size\":1.5}"},
		{name: "array root", body: "[]"},
		{name: "null root", body: "null"},
		{name: "opaque wrapper query", body: "{\"query\":{\"wrapper\":{\"query\":\"encoded\"}}}"},
		{name: "scroll context", body: "{\"scroll\":\"1m\"}"},
		{name: "search after cursor", body: "{\"search_after\":[\"cursor\"]}"},
	}
	for _, tt := range invalid {
		t.Run(tt.name, func(t *testing.T) {
			if err := p.ValidateSearchBody([]byte(tt.body)); err == nil {
				t.Fatalf("expected rejection for %s", tt.body)
			}
		})
	}
}
