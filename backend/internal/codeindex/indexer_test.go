package codeindex

import (
	"strings"
	"testing"
)

func TestAnalyzeGoBuildsSymbolsImportsCallsAndRoutes(t *testing.T) {
	files := []SourceFile{
		{
			Path: "internal/handler.go", BlobSHA: "blob-a", ContentSHA256: "hash-a",
			Content: []byte("package handler\n" +
				"type Router struct{}\n" +
				"func (Router) GET(string, func()) {}\n" +
				"func Serve() { helper() }\n" +
				"func helper() {}\n" +
				"func Register(r Router) { r.GET(\"/orders\", Serve) }\n" +
				"type Request struct { ID string }\n"),
		},
	}
	result := AnalyzeWithModule(files, "example.com/handler")
	if len(result.Files) != 1 || len(result.Symbols) < 7 {
		t.Fatalf("unexpected indexed result: files=%d symbols=%d", len(result.Files), len(result.Symbols))
	}
	hasResolvedCall, hasRoute := false, false
	for _, edge := range result.Edges {
		if edge.RelationType == "CALLS" && edge.TargetRef == "helper" && edge.Resolution == "RESOLVED" {
			hasResolvedCall = true
		}
		if edge.RelationType == "DECLARES_ROUTE" && edge.TargetRef == "GET /orders" {
			hasRoute = true
		}
	}
	if !hasResolvedCall {
		t.Fatalf("expected Go type checker to resolve helper call: %#v warnings=%#v", result.Edges, result.Warnings)
	}
	if !hasRoute {
		t.Fatalf("expected route declaration: %#v", result.Edges)
	}
}

func TestAnalyzeGoTypesResolvesCrossPackageFunctionsAndMethods(t *testing.T) {
	files := []SourceFile{
		{
			Path: "internal/mathx/calc.go",
			Content: []byte("package mathx\n" +
				"type Calc struct{}\n" +
				"func Add(a, b int) int { return a + b }\n" +
				"func (Calc) Multiply(a, b int) int { return a * b }\n"),
		},
		{
			Path: "service/compute.go",
			Content: []byte("package service\n" +
				"import \"example.com/app/internal/mathx\"\n" +
				"func Compute(c mathx.Calc) int { return mathx.Add(2, 3) + c.Multiply(4, 5) }\n"),
		},
	}
	result := AnalyzeWithModule(files, "example.com/app")
	resolved := make(map[string]string)
	hasLocalImport := false
	for _, edge := range result.Edges {
		if edge.RelationType == "CALLS" && edge.Resolution == "RESOLVED" {
			resolved[edge.TargetRef] = edge.TargetKey
		}
		if edge.RelationType == "IMPORTS" && edge.TargetRef == "example.com/app/internal/mathx" {
			hasLocalImport = true
		}
	}
	if !hasLocalImport {
		t.Fatalf("expected cross-package import edge: %#v", result.Edges)
	}
	if result.TypeCheckedPackages != 2 {
		t.Fatalf("expected both local packages to type-check, got %d warnings=%#v", result.TypeCheckedPackages, result.Warnings)
	}
	if len(resolved) != 2 {
		t.Fatalf("expected both imported function and selected method to resolve; got %#v warnings=%#v", resolved, result.Warnings)
	}
	if !strings.Contains(resolved["mathx.Add"], "internal/mathx/calc.go") {
		t.Fatalf("package-qualified call did not resolve to local source symbol: %#v", resolved)
	}
	if !strings.Contains(resolved["c.Multiply"], "internal/mathx/calc.go") {
		t.Fatalf("method selection did not resolve to local source symbol: %#v", resolved)
	}
}

func TestAnalyzeKeepsNameOnlyCallsUnresolvedWithoutModuleTypes(t *testing.T) {
	files := []SourceFile{
		{Path: "one/one.go", Content: []byte("package one\nfunc helper() {}\nfunc Call() { helper() }\n")},
		{Path: "two/two.go", Content: []byte("package two\nfunc helper() {}\n")},
	}
	result := AnalyzeWithModule(files, "example.com/guard")
	if result.TypeCheckedPackages != 1 {
		t.Fatalf("expected only the unrelated package to type-check, got %d packages and warnings %#v", result.TypeCheckedPackages, result.Warnings)
	}
	for _, edge := range result.Edges {
		if edge.RelationType == "CALLS" && edge.TargetRef == "helper" {
			if edge.Resolution != "UNRESOLVED" || edge.TargetKey != "" {
				t.Fatalf("syntax-only index must not guess a target: %#v", edge)
			}
		}
	}
}

func TestParseModulePath(t *testing.T) {
	got := ParseModulePath([]byte("// module header\nmodule example.com/acme/trace\n\ngo 1.24.0\n"))
	if got != "example.com/acme/trace" {
		t.Fatalf("unexpected module path %q", got)
	}
}

func TestAnalyzeVueAndTypeScriptStructure(t *testing.T) {
	files := []SourceFile{
		{Path: "src/views/Orders.vue", BlobSHA: "blob-vue", ContentSHA256: "hash-vue", Content: []byte("<template><div/></template>\n<script setup lang=\"ts\">\nimport { getOrder } from \"../api/orders\";\nfunction loadOrders() { return getOrder(); }\nconst saveOrder = async () => {};\n</script>\n")},
		{Path: "src/api/orders.ts", BlobSHA: "blob-ts", ContentSHA256: "hash-ts", Content: []byte("export interface Order { id: string }\nexport const getOrder = () => fetch('/api/orders');\n")},
	}
	result := Analyze(files)
	kinds := map[string]bool{}
	importFound := false
	for _, symbol := range result.Symbols {
		kinds[symbol.Kind] = true
	}
	for _, edge := range result.Edges {
		if edge.RelationType == "IMPORTS" && edge.TargetRef == "../api/orders" {
			importFound = true
		}
	}
	for _, kind := range []string{"COMPONENT", "FUNCTION", "INTERFACE"} {
		if !kinds[kind] {
			t.Fatalf("expected %s symbol, got %#v", kind, kinds)
		}
	}
	if !importFound {
		t.Fatalf("expected Vue script import edge: %#v", result.Edges)
	}
	var loadLine int
	for _, symbol := range result.Symbols {
		if symbol.Name == "loadOrders" {
			loadLine = symbol.LineStart
		}
	}
	if loadLine != 4 {
		t.Fatalf("expected original .vue line 4, got %d", loadLine)
	}
}

func TestAnalyzeMarksGoParseErrorsAndUnsupportedFiles(t *testing.T) {
	result := Analyze([]SourceFile{
		{Path: "broken.go", Content: []byte("package main\nfunc {")},
		{Path: "assets/icon.png", Content: []byte{0, 1, 2}},
		{Path: "binary.vue", Content: []byte{0xff, 0xfe}},
	})
	if !result.Partial {
		t.Fatal("expected partial index result")
	}
	statuses := map[string]string{}
	for _, file := range result.Files {
		statuses[file.Path] = file.ParseStatus
	}
	if statuses["broken.go"] != "PARSE_ERROR" || statuses["binary.vue"] != "UNSUPPORTED" {
		t.Fatalf("unexpected parse statuses: %#v", statuses)
	}
	if strings.Contains(strings.Join(result.Warnings, " "), "assets/icon.png") {
		t.Fatal("unsupported non-source extensions should be ignored")
	}
}
