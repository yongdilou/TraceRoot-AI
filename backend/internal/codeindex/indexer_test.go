package codeindex

import (
	"strings"
	"testing"
)

func TestAnalyzeGoBuildsSymbolsImportsCallsAndRoutes(t *testing.T) {
	files := []SourceFile{
		{Path:"internal/handler.go", BlobSHA:"blob-a", ContentSHA256:"hash-a", Content:[]byte("package handler\nimport \"net/http\"\nfunc Serve() { helper(); http.ListenAndServe(\":8080\", nil) }\nfunc helper() {}\nfunc Register(r Router) { r.GET(\"/orders\", Serve) }\ntype Request struct { ID string }\n")},
	}
	result := Analyze(files)
	if len(result.Files) != 1 || len(result.Symbols) < 5 {
		t.Fatalf("unexpected indexed result: files=%d symbols=%d", len(result.Files), len(result.Symbols))
	}
	hasResolvedCall, hasImport, hasRoute := false, false, false
	for _, edge := range result.Edges {
		if edge.RelationType == "CALLS" && edge.TargetRef == "helper" && edge.Resolution == "RESOLVED" {
			hasResolvedCall = true
		}
		if edge.RelationType == "IMPORTS" && edge.TargetRef == "net/http" {
			hasImport = true
		}
		if edge.RelationType == "DECLARES_ROUTE" && edge.TargetRef == "GET /orders" {
			hasRoute = true
		}
	}
	if !hasResolvedCall { t.Fatalf("expected local helper call to resolve: %#v", result.Edges) }
	if !hasImport { t.Fatalf("expected import edge: %#v", result.Edges) }
	if !hasRoute { t.Fatalf("expected route declaration: %#v", result.Edges) }
}

func TestAnalyzeVueAndTypeScriptStructure(t *testing.T) {
	files := []SourceFile{
		{Path:"src/views/Orders.vue", BlobSHA:"blob-vue", ContentSHA256:"hash-vue", Content:[]byte("<template><div/></template>\n<script setup lang=\"ts\">\nimport { getOrder } from \"../api/orders\";\nfunction loadOrders() { return getOrder(); }\nconst saveOrder = async () => {};\n</script>\n")},
		{Path:"src/api/orders.ts", BlobSHA:"blob-ts", ContentSHA256:"hash-ts", Content:[]byte("export interface Order { id: string }\nexport const getOrder = () => fetch('/api/orders');\n")},
	}
	result := Analyze(files)
	kinds := map[string]bool{}
	importFound := false
	for _, symbol := range result.Symbols { kinds[symbol.Kind] = true }
	for _, edge := range result.Edges {
		if edge.RelationType == "IMPORTS" && edge.TargetRef == "../api/orders" { importFound = true }
	}
	for _, kind := range []string{"COMPONENT", "FUNCTION", "INTERFACE"} {
		if !kinds[kind] { t.Fatalf("expected %s symbol, got %#v", kind, kinds) }
	}
	if !importFound { t.Fatalf("expected Vue script import edge: %#v", result.Edges) }
	var loadLine int
	for _, symbol := range result.Symbols {
		if symbol.Name == "loadOrders" { loadLine = symbol.LineStart }
	}
	if loadLine != 4 { t.Fatalf("expected original .vue line 4, got %d", loadLine) }
}

func TestAnalyzeMarksGoParseErrorsAndUnsupportedFiles(t *testing.T) {
	result := Analyze([]SourceFile{
		{Path:"broken.go", Content:[]byte("package main\nfunc {")},
		{Path:"assets/icon.png", Content:[]byte{0, 1, 2}},
		{Path:"binary.vue", Content:[]byte{0xff, 0xfe}},
	})
	if !result.Partial { t.Fatal("expected partial index result") }
	statuses := map[string]string{}
	for _, file := range result.Files { statuses[file.Path] = file.ParseStatus }
	if statuses["broken.go"] != "PARSE_ERROR" || statuses["binary.vue"] != "UNSUPPORTED" {
		t.Fatalf("unexpected parse statuses: %#v", statuses)
	}
	if strings.Contains(strings.Join(result.Warnings, " "), "assets/icon.png") {
		t.Fatal("unsupported non-source extensions should be ignored")
	}
}
