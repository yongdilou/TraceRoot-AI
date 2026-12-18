package runtimetrace

import (
	"encoding/json"
	"strings"
	"testing"
)

const validOTLP = `{
  "resourceSpans": [{
    "resource": {"attributes": [
      {"key":"service.name","value":{"stringValue":"orders"}},
      {"key":"service.namespace","value":{"stringValue":"commerce"}},
      {"key":"service.version","value":{"stringValue":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}},
      {"key":"deployment.id","value":{"stringValue":"deploy-42"}},
      {"key":"deployment.environment.name","value":{"stringValue":"staging"}}
    ]},
    "scopeSpans": [{
      "scope":{"name":"example"},
      "spans":[{
        "traceId":"0123456789abcdef0123456789abcdef",
        "spanId":"0123456789abcdef",
        "parentSpanId":"1111111111111111",
        "name":"InventoryService/GetItem",
        "kind":2,
        "startTimeUnixNano":"1766000000000000000",
        "endTimeUnixNano":"1766000000000001000",
        "attributes":[
          {"key":"rpc.service","value":{"stringValue":"InventoryService"}},
          {"key":"rpc.method","value":{"stringValue":"GetItem"}},
          {"key":"http.request.method","value":{"stringValue":"get"}},
          {"key":"http.route","value":{"stringValue":"/orders/{order_id}"}},
          {"key":"user.email","value":{"stringValue":"private@example.test"}}
        ],
        "status":{"code":1}
      }]
    }]
  }]
}`

func TestParseOTLPJSONExtractsVersionAndSafeSpanAttributes(t *testing.T) {
	spans, err := ParseOTLPJSON([]byte(validOTLP))
	if err != nil { t.Fatal(err) }
	if len(spans) != 1 { t.Fatalf("expected one span, got %d", len(spans)) }
	span := spans[0]
	if span.ServiceName != "orders" || span.ServiceNamespace != "commerce" ||
		span.DeploymentID != "deploy-42" || span.Environment != "staging" {
		t.Fatalf("resource attributes missing: %#v", span)
	}
	if span.CommitSHA != "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" {
		t.Fatalf("commit SHA not extracted: %q", span.CommitSHA)
	}
	if span.DurationNS != 1000 || span.Name != "InventoryService/GetItem" || span.Kind != 2 {
		t.Fatalf("span data not normalized: %#v", span)
	}
	if span.Attributes["rpc.service"] != "InventoryService" || span.Attributes["rpc.method"] != "GetItem" {
		t.Fatalf("RPC attributes not retained: %#v", span.Attributes)
	}
	if span.Attributes["http.request.method"] != "GET" || span.Attributes["http.route"] != "/orders/{order_id}" {
		t.Fatalf("HTTP route attributes not retained or method not normalized: %#v", span.Attributes)
	}
	if _, ok := span.Attributes["user.email"]; ok {
		t.Fatal("non-allowlisted attribute should not be retained")
	}
	encoded, err := json.Marshal(span)
	if err != nil { t.Fatal(err) }
	if strings.Contains(string(encoded), "private@example.test") {
		t.Fatal("sensitive attribute leaked into normalized span")
	}
}

func TestParseOTLPJSONRejectsInvalidTraceIDsAndTimeRanges(t *testing.T) {
	cases := []struct{name, old, replacement string}{
		{"zero trace id", `"traceId":"0123456789abcdef0123456789abcdef"`, `"traceId":"00000000000000000000000000000000"`},
		{"short span id", `"spanId":"0123456789abcdef"`, `"spanId":"abc"`},
		{"end before start", `"endTimeUnixNano":"1766000000000001000"`, `"endTimeUnixNano":"1765999999999999999"`},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			payload := strings.Replace(validOTLP, test.old, test.replacement, 1)
			if _, err := ParseOTLPJSON([]byte(payload)); err == nil {
				t.Fatal("expected invalid OTLP span to be rejected")
			}
		})
	}
}

func TestParseOTLPJSONRejectsConflictingAndDuplicateRuntimeIdentity(t *testing.T) {
	conflict := strings.Replace(validOTLP,
		`{"key":"service.version","value":{"stringValue":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}}`,
		`{"key":"service.version","value":{"stringValue":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}}, {"key":"git.commit.id","value":{"stringValue":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}}`, 1)
	spans, err := ParseOTLPJSON([]byte(conflict))
	if err != nil { t.Fatal(err) }
	if spans[0].CommitSHA != "" {
		t.Fatalf("conflicting version identifiers must not be linked: %q", spans[0].CommitSHA)
	}

	duplicate := `{"resourceSpans":[{"resource":{"attributes":[{"key":"service.name","value":{"stringValue":"svc"}}]},"scopeSpans":[{"spans":[
	{"traceId":"0123456789abcdef0123456789abcdef","spanId":"0123456789abcdef","name":"one","kind":1,"startTimeUnixNano":"1766000000000000000","endTimeUnixNano":"1766000000000000001"},
	{"traceId":"0123456789abcdef0123456789abcdef","spanId":"0123456789abcdef","name":"two","kind":1,"startTimeUnixNano":"1766000000000000000","endTimeUnixNano":"1766000000000000001"}
]}]}]} `
	if _, err := ParseOTLPJSON([]byte(duplicate)); err == nil {
		t.Fatal("duplicate traceId/spanId pair should be rejected")
	}
}

func TestParseOTLPJSONRequiresServiceNameAndBoundsPayload(t *testing.T) {
	missingService := strings.Replace(validOTLP,
		`{"key":"service.name","value":{"stringValue":"orders"}},`, "", 1)
	if _, err := ParseOTLPJSON([]byte(missingService)); err == nil {
		t.Fatal("service.name is required")
	}
	if _, err := ParseOTLPJSON(make([]byte, MaxPayloadBytes+1)); err == nil {
		t.Fatal("oversized payload should be rejected")
	}
}
