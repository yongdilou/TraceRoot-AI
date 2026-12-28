package codeindex

import "testing"

func TestAnalyzeLinksSameFileNamedFrontendFunctionCalls(t *testing.T) {
	files := []SourceFile{
		{
			Path: "frontend/src/api/orders.ts",
			Content: []byte(
				"function buildOrdersRequest() {\n" +
					"  return axios.get('/api/orders')\n" +
					"}\n" +
					"export function loadOrders() {\n" +
					"  // buildOrdersRequest() is only a comment\n" +
					"  const example = \"buildOrdersRequest()\"\n" +
					"  client.buildOrdersRequest()\n" +
					"  return buildOrdersRequest()\n" +
					"}\n" +
					"function normalizeOrder(input: string) { return input }\n" +
					"function normalizeOrder(input: number) { return input }\n" +
					"export function saveOrder() { return normalizeOrder('draft') }\n",
			),
		},
	}
	result := Analyze(files)

	functionsByName := make(map[string][]Symbol)
	for _, symbol := range result.Symbols {
		if symbol.Kind == "FUNCTION" && symbol.FilePath == "frontend/src/api/orders.ts" {
			functionsByName[symbol.Name] = append(functionsByName[symbol.Name], symbol)
		}
	}
	if len(functionsByName["buildOrdersRequest"]) != 1 || len(functionsByName["loadOrders"]) != 1 ||
		len(functionsByName["saveOrder"]) != 1 || len(functionsByName["normalizeOrder"]) != 2 {
		t.Fatalf("expected uniquely named helpers and duplicate normalize candidates: %#v", functionsByName)
	}

	loadOrdersKey := functionsByName["loadOrders"][0].Key
	buildOrdersRequestKey := functionsByName["buildOrdersRequest"][0].Key
	saveOrderKey := functionsByName["saveOrder"][0].Key

	var resolved, ambiguous int
	for _, edge := range result.Edges {
		if edge.RelationType != "CALLS_FRONTEND_FUNCTION" {
			continue
		}
		switch edge.TargetRef {
		case "buildOrdersRequest":
			if edge.SourceKey != loadOrdersKey || edge.TargetKey != buildOrdersRequestKey || edge.Resolution != "RESOLVED" {
				t.Fatalf("expected loadOrders to resolve its direct local helper call: %#v", edge)
			}
			if edge.LineNumber != 8 {
				t.Fatalf("callsite line must be preserved, got %#v", edge)
			}
			if edge.Metadata["resolution_basis"] != "same_file_named_function_callsite" {
				t.Fatalf("missing resolution provenance: %#v", edge.Metadata)
			}
			resolved++
		case "normalizeOrder":
			if edge.SourceKey != saveOrderKey || edge.TargetKey != "" || edge.Resolution != "AMBIGUOUS" {
				t.Fatalf("duplicate same-file function names must remain ambiguous: %#v", edge)
			}
			if edge.Metadata["candidate_count"] != 2 {
				t.Fatalf("ambiguous edge must report both candidates: %#v", edge.Metadata)
			}
			ambiguous++
		default:
			t.Fatalf("unexpected local function edge: %#v", edge)
		}
	}
	if resolved != 1 || ambiguous != 1 {
		t.Fatalf("expected one resolved and one ambiguous local call, got resolved=%d ambiguous=%d edges=%#v", resolved, ambiguous, result.Edges)
	}
}

func TestAnalyzeDoesNotCreateLocalFunctionEdgesForTopLevelOrUnknownCallbackCalls(t *testing.T) {
	files := []SourceFile{
		{
			Path: "frontend/src/api/orders.ts",
			Content: []byte(
				"function requestOrders() { return axios.get('/api/orders') }\n" +
					"requestOrders()\n" +
					"export function loadWithCallback() {\n" +
					"  register(() => requestOrders())\n" +
					"  return requestOrders()\n" +
					"}\n",
			),
		},
	}
	result := Analyze(files)
	var localCalls int
	for _, edge := range result.Edges {
		if edge.RelationType == "CALLS_FRONTEND_FUNCTION" && edge.Metadata["resolution_basis"] == "same_file_named_function_callsite" {
			localCalls++
			t.Fatalf("top-level or anonymous callback calls must not create confirmed local edges: %#v", edge)
		}
	}
	if localCalls != 0 {
		t.Fatalf("unexpected local call edges: %d", localCalls)
	}
}
