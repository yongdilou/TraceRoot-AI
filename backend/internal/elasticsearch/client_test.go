package elasticsearch

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSearchUsesAllowlistedReadOnlyEndpoint(t *testing.T) {
	var gotAuth, gotPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"took":3,"timed_out":false,"hits":{"total":{"value":1},"hits":[{"_index":"app-logs-2026","_id":"doc-1","_source":{"message":"ok"}}]}}`))
	}))
	defer server.Close()

	client, err := NewClient(Config{
		BaseURL: server.URL, APIKey: "test-api-key",
		AllowedIndexPatterns: []string{"app-logs-*"}, Timeout: time.Second,
	})
	if err != nil { t.Fatal(err) }
	result, err := client.Search(context.Background(), "app-logs-2026", []byte(`{"query":{"match_all":{}}}`))
	if err != nil { t.Fatal(err) }
	if gotPath != "/app-logs-2026/_search" { t.Fatalf("unexpected path %q", gotPath) }
	if gotAuth != "ApiKey test-api-key" { t.Fatalf("unexpected auth header %q", gotAuth) }
	if result.Total != 1 || len(result.Hits) != 1 { t.Fatalf("unexpected result %#v", result) }
}

func TestSearchRejectsUnlistedIndexBeforeNetwork(t *testing.T) {
	client, err := NewClient(Config{BaseURL:"http://127.0.0.1:1",AllowedIndexPatterns:[]string{"allowed-*"}})
	if err != nil { t.Fatal(err) }
	_, err = client.Search(context.Background(),"not-allowed",[]byte(`{"query":{"match_all":{}}}`))
	if err == nil || !strings.Contains(err.Error(),"not allowed") {
		t.Fatalf("expected allowlist rejection, got %v",err)
	}
}

func TestSearchBlocksScriptDSL(t *testing.T) {
	client, err := NewClient(Config{BaseURL:"http://127.0.0.1:1",AllowedIndexPatterns:[]string{"app-*"}})
	if err != nil { t.Fatal(err) }
	_, err = client.Search(context.Background(),"app-logs",[]byte(`{"script_fields":{"x":{"script":"return 1"}}}`))
	if err == nil || !strings.Contains(err.Error(),"read-only policy") {
		t.Fatalf("expected script query rejection, got %v",err)
	}
}

func TestNewClientRejectsCredentialBearingBaseURL(t *testing.T) {
	_, err := NewClient(Config{BaseURL:"http://user:password@example.com",AllowedIndexPatterns:[]string{"app-logs-*"}})
	if err == nil { t.Fatal("expected credential-bearing URL to be rejected") }
}

func TestRedactSourceRecursively(t *testing.T) {
	source := map[string]any{
		"request_id":"req-1",
		"customer_email":"user@example.com",
		"nested":map[string]any{"accessToken":"secret","status":"ok"},
		"items":[]any{map[string]any{"phone_number":"123","name":"demo"}},
	}
	got := RedactSource(source)
	raw,_ := json.Marshal(got)
	text:=string(raw)
	for _, visible:=range []string{"req-1","[REDACTED]","demo","ok"} {
		if !strings.Contains(text,visible) { t.Fatalf("expected %q in %s",visible,text) }
	}
	for _, forbidden:=range []string{"user@example.com","secret","123"} {
		if strings.Contains(text,forbidden) { t.Fatalf("sensitive value %q leaked: %s",forbidden,text) }
	}
	if source["customer_email"]!="user@example.com" { t.Fatal("redaction must not mutate caller-owned data") }
}

func TestNewClientRequiresAnExplicitIndexAllowlist(t *testing.T) {
	_, err := NewClient(Config{BaseURL: "http://127.0.0.1:9200"})
	if err == nil {
		t.Fatal("empty index allowlist must fail closed")
	}
}

func TestSearchRejectsEncodedIndexPathThatTargetsWriteOperationBeforeNetwork(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"took":0,"timed_out":false,"hits":{"total":{"value":0},"hits":[]}}`))
	}))
	defer server.Close()

	client, err := NewClient(Config{
		BaseURL: server.URL,
		AllowedIndexPatterns: []string{"app-logs-*"},
		Timeout: time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}

	_, err = client.Search(context.Background(), "app-logs-prod/_update", []byte(`{"query":{"match_all":{}}}`))
	if err == nil {
		t.Fatal("expected encoded index path targeting a write operation to be rejected")
	}
	if requests != 0 {
		t.Fatalf("write-like path reached Elasticsearch: received %d requests", requests)
	}
}
