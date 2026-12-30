package codeindex

import "testing"

func TestAnalyzeResolvesImportedHelperCallBetweenNamedFunctions(t *testing.T) {
	files := []SourceFile{
		{
			Path: "frontend/src/api/orders.ts",
			Content: []byte("import { buildRequest as makeRequest } from \"./request\"\n" +
				"export function listOrders() {\n" +
				"  return makeRequest()\n" +
				"}\n"),
		},
		{
			Path: "frontend/src/api/request.ts",
			Content: []byte("export function buildRequest() {\n" +
				"  return { path: \"/api/orders\" }\n" +
				"}\n"),
		},
	}

	result := Analyze(files)
	var callerKey, targetKey string
	for _, symbol := range result.Symbols {
		if symbol.Kind != "FUNCTION" {
			continue
		}
		switch {
		case symbol.FilePath == "frontend/src/api/orders.ts" && symbol.Name == "listOrders":
			callerKey = symbol.Key
		case symbol.FilePath == "frontend/src/api/request.ts" && symbol.Name == "buildRequest":
			targetKey = symbol.Key
		}
	}
	if callerKey == "" || targetKey == "" {
		t.Fatalf("expected caller and exported helper symbols: %#v", result.Symbols)
	}

	var calls int
	for _, edge := range result.Edges {
		if edge.RelationType != "CALLS_FRONTEND_FUNCTION" || edge.SourceKey != callerKey {
			continue
		}
		if edge.TargetKey != targetKey || edge.Resolution != "RESOLVED" || edge.TargetRef != "./request#buildRequest" {
			t.Fatalf("expected exact relative-import helper link: %#v", edge)
		}
		if edge.LineNumber != 3 {
			t.Fatalf("expected source callsite line 3, got %#v", edge)
		}
		if edge.Metadata["local_name"] != "makeRequest" ||
			edge.Metadata["export_name"] != "buildRequest" ||
			edge.Metadata["resolution_basis"] != "relative_named_import_function_callsite" {
			t.Fatalf("expected import and callsite provenance: %#v", edge.Metadata)
		}
		calls++
	}
	if calls != 1 {
		t.Fatalf("expected one imported helper call edge, got %d: %#v", calls, result.Edges)
	}
}

func TestAnalyzeKeepsImportedHelperModuleAmbiguityExplicit(t *testing.T) {
	files := []SourceFile{
		{Path: "frontend/src/api/orders.ts", Content: []byte("import { buildRequest } from \"./request\"\n" +
			"export function listOrders() { return buildRequest() }\n")},
		{Path: "frontend/src/api/request.ts", Content: []byte("export function buildRequest() {}\n")},
		{Path: "frontend/src/api/request.js", Content: []byte("export function buildRequest() {}\n")},
	}
	result := Analyze(files)

	var calls int
	for _, edge := range result.Edges {
		if edge.RelationType != "CALLS_FRONTEND_FUNCTION" || edge.TargetRef != "./request#buildRequest" {
			continue
		}
		if edge.Resolution != "AMBIGUOUS" || edge.TargetKey != "" || edge.Metadata["module_candidate_count"] != 2 {
			t.Fatalf("multiple relative module candidates must stay ambiguous: %#v", edge)
		}
		calls++
	}
	if calls != 1 {
		t.Fatalf("expected one ambiguous imported helper edge, got %d: %#v", calls, result.Edges)
	}
}

func TestAnalyzeKeepsUnexportedImportedHelperUnresolved(t *testing.T) {
	files := []SourceFile{
		{Path: "frontend/src/api/orders.ts", Content: []byte("import { buildRequest } from \"./request\"\n" +
			"export function listOrders() { return buildRequest() }\n")},
		{Path: "frontend/src/api/request.ts", Content: []byte("function buildRequest() {}\n")},
	}
	result := Analyze(files)

	for _, edge := range result.Edges {
		if edge.RelationType == "CALLS_FRONTEND_FUNCTION" && edge.TargetRef == "./request#buildRequest" {
			if edge.Resolution != "UNRESOLVED" || edge.TargetKey != "" {
				t.Fatalf("unexported helpers must not be selected: %#v", edge)
			}
			return
		}
	}
	t.Fatalf("expected an explicit unresolved imported-helper edge: %#v", result.Edges)
}

func TestAnalyzeDoesNotLinkTopLevelOrNonExecutableImportedHelperCalls(t *testing.T) {
	files := []SourceFile{
		{Path: "frontend/src/api/orders.ts", Content: []byte("import { buildRequest } from \"./request\"\n" +
			"buildRequest()\n" +
			"// buildRequest()\n" +
			"const example = \"buildRequest()\"\n" +
			"export function listOrders() {\n" +
			"  // buildRequest()\n" +
			"  const sample = \"buildRequest()\"\n" +
			"  return sample\n" +
			"}\n")},
		{Path: "frontend/src/api/request.ts", Content: []byte("export function buildRequest() {}\n")},
	}
	result := Analyze(files)
	for _, edge := range result.Edges {
		if edge.RelationType == "CALLS_FRONTEND_FUNCTION" && edge.TargetRef == "./request#buildRequest" {
			t.Fatalf("top-level, comment and string decoys must not produce imported helper edges: %#v", edge)
		}
	}
}

func TestAnalyzeDoesNotLinkImportedHelperInsideUnknownCallback(t *testing.T) {
	files := []SourceFile{
		{Path: "frontend/src/api/orders.ts", Content: []byte("import { buildRequest } from \"./request\"\n" +
			"export function listOrders() {\n" +
			"  register(() => buildRequest())\n" +
			"}\n")},
		{Path: "frontend/src/api/request.ts", Content: []byte("export function buildRequest() {}\n")},
	}
	result := Analyze(files)
	for _, edge := range result.Edges {
		if edge.RelationType == "CALLS_FRONTEND_FUNCTION" && edge.TargetRef == "./request#buildRequest" {
			t.Fatalf("calls in an unsupported anonymous callback must remain unlinked: %#v", edge)
		}
	}
}

func TestAnalyzeDoesNotTreatShadowedImportedHelperAsImportCall(t *testing.T) {
	files := []SourceFile{
		{Path: "frontend/src/api/orders.ts", Content: []byte("import { buildRequest } from \"./request\"\n" +
			"export function listOrders(buildRequest: () => void) {\n" +
			"  buildRequest()\n" +
			"}\n")},
		{Path: "frontend/src/api/request.ts", Content: []byte("export function buildRequest() {}\n")},
	}
	result := Analyze(files)
	for _, edge := range result.Edges {
		if edge.RelationType == "CALLS_FRONTEND_FUNCTION" && edge.TargetRef == "./request#buildRequest" {
			t.Fatalf("a parameter that shadows an import must not produce a resolved module edge: %#v", edge)
		}
	}
}


func TestAnalyzeResolvesInlineTypeAndRuntimeHelperImports(t *testing.T) {
	files := []SourceFile{
		{Path: "frontend/src/api/orders.ts", Content: []byte("import { type RequestShape, buildRequest as makeRequest } from \"./request\"\n" +
			"export function listOrders() { return makeRequest() }\n")},
		{Path: "frontend/src/api/request.ts", Content: []byte("export function buildRequest() {}\n")},
	}
	result := Analyze(files)

	var resolved int
	for _, edge := range result.Edges {
		if edge.RelationType != "CALLS_FRONTEND_FUNCTION" || edge.TargetRef != "./request#buildRequest" {
			continue
		}
		if edge.Resolution != "RESOLVED" || edge.TargetKey == "" || edge.Metadata["local_name"] != "makeRequest" {
			t.Fatalf("inline type-only bindings must not disrupt the runtime imported helper: %#v", edge)
		}
		resolved++
	}
	if resolved != 1 {
		t.Fatalf("expected one runtime imported helper edge, got %d: %#v", resolved, result.Edges)
	}
}

func TestAnalyzeKeepsImportedHelperPathAliasUnresolved(t *testing.T) {
	files := []SourceFile{
		{Path: "frontend/src/api/orders.ts", Content: []byte("import { buildRequest } from \"@/api/request\"\n" +
			"export function listOrders() { return buildRequest() }\n")},
		{Path: "frontend/src/api/request.ts", Content: []byte("export function buildRequest() {}\n")},
	}
	result := Analyze(files)

	for _, edge := range result.Edges {
		if edge.RelationType == "CALLS_FRONTEND_FUNCTION" && edge.TargetRef == "@/api/request#buildRequest" {
			if edge.Resolution != "UNRESOLVED" || edge.TargetKey != "" {
				t.Fatalf("unconfigured path aliases must not select a helper target: %#v", edge)
			}
			return
		}
	}
	t.Fatalf("expected an unresolved path-alias callsite edge: %#v", result.Edges)
}

func TestAnalyzeResolvesImportedExportedArrowHelper(t *testing.T) {
	files := []SourceFile{
		{Path: "frontend/src/api/orders.ts", Content: []byte("import { buildRequest } from \"./request\"\n" +
			"export function listOrders() { return buildRequest() }\n")},
		{Path: "frontend/src/api/request.ts", Content: []byte("export const buildRequest = () => ({ path: \"/api/orders\" })\n")},
	}
	result := Analyze(files)

	var target string
	for _, symbol := range result.Symbols {
		if symbol.FilePath == "frontend/src/api/request.ts" && symbol.Kind == "FUNCTION" && symbol.Name == "buildRequest" {
			target = symbol.Key
		}
	}
	if target == "" {
		t.Fatalf("expected an exported arrow FUNCTION symbol: %#v", result.Symbols)
	}
	for _, edge := range result.Edges {
		if edge.RelationType == "CALLS_FRONTEND_FUNCTION" && edge.TargetRef == "./request#buildRequest" {
			if edge.Resolution != "RESOLVED" || edge.TargetKey != target {
				t.Fatalf("an explicitly exported named arrow should resolve uniquely: %#v", edge)
			}
			return
		}
	}
	t.Fatalf("expected an imported arrow helper edge: %#v", result.Edges)
}
