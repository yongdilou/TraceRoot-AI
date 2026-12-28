package codeindex

import "testing"

func TestAnalyzeResolvesVueNamedAPIFunctionHelper(t *testing.T) {
	files := []SourceFile{
		{Path:"frontend/src/views/Orders.vue",Content:[]byte("<script setup lang=\"ts\">\nimport { getOrders as loadOrders } from '../api/orders'\nconst refresh = () => loadOrders()\n</script>\n")},
		{Path:"frontend/src/api/orders.ts",Content:[]byte("import axios from 'axios'\nexport function getOrders() {\n  return axios.get('/api/orders')\n}\n")},
		{Path:"backend/routes.go",Content:[]byte("package backend\ntype Router struct{}\nfunc (Router) GET(string, func()) {}\nfunc ListOrders() {}\nfunc Register(r Router) { r.GET(\"/api/orders\", ListOrders) }\n")},
	}
	result:=Analyze(files)
	var componentKey,functionKey string
	for _,s:=range result.Symbols {
		if s.Kind=="COMPONENT" {componentKey=s.Key}
		if s.Kind=="FUNCTION"&&s.FilePath=="frontend/src/api/orders.ts"&&s.Name=="getOrders" {functionKey=s.Key}
	}
	if componentKey==""||functionKey=="" {t.Fatalf("expected component and exported helper symbols: %#v",result.Symbols)}
	var resolved,apiCalls,routeMatches int
	for _,e:=range result.Edges {
		switch e.RelationType {
		case "CALLS_FRONTEND_FUNCTION":
			if e.SourceKey!=componentKey||e.TargetKey!=functionKey||e.Resolution!="RESOLVED" {t.Fatalf("expected exact component-to-helper edge: %#v",e)}
			if e.LineNumber!=3 {t.Fatalf("callsite line must be preserved, got %#v",e)}
			resolved++
		case "DECLARES_API_CALL":
			if e.SourceKey!=functionKey {t.Fatalf("helper API call should be owned by its uniquely parsed function: %#v",e)}
			apiCalls++
		case "MATCHES_ROUTE":
			if e.Resolution=="RESOLVED" {routeMatches++}
		}
	}
	if resolved!=1||apiCalls!=1||routeMatches!=1 {t.Fatalf("unexpected graph counts resolved=%d apiCalls=%d routeMatches=%d edges=%#v",resolved,apiCalls,routeMatches,result.Edges)}
}

func TestAnalyzeKeepsAmbiguousAndUnsupportedFrontendHelperImportsExplicit(t *testing.T) {
	files:=[]SourceFile{
		{Path:"frontend/src/views/Orders.vue",Content:[]byte("<script>\nimport { getOrders } from '../api/orders'\ngetOrders()\n</script>")},
		{Path:"frontend/src/api/orders.ts",Content:[]byte("export function getOrders() {}")},
		{Path:"frontend/src/api/orders.js",Content:[]byte("export function getOrders() {}")},
		{Path:"frontend/src/views/Other.vue",Content:[]byte("<script>\nimport { getOrders } from '@/api/orders'\ngetOrders()\n</script>")},
	}
	result:=Analyze(files)
	var ambiguous,unresolved int
	for _,e:=range result.Edges {
		if e.RelationType!="CALLS_FRONTEND_FUNCTION" {continue}
		switch e.Resolution {
		case "AMBIGUOUS":
			if e.TargetKey!="" {t.Fatalf("ambiguous helper must not select a target: %#v",e)}
			ambiguous++
		case "UNRESOLVED":
			if e.TargetKey!="" {t.Fatalf("unsupported alias must not select a target: %#v",e)}
			unresolved++
		}
	}
	if ambiguous!=1||unresolved!=1 {t.Fatalf("expected one ambiguous and one unresolved helper edge, got ambiguous=%d unresolved=%d edges=%#v",ambiguous,unresolved,result.Edges)}
}

func TestFrontendIdentifierCallsIgnoreCommentsAndStrings(t *testing.T) {
	content:="// loadOrders()\nconst example = \"loadOrders()\";\n/* loadOrders() */\nloadOrders()"
	got:=frontendIdentifierCalls(content,"loadOrders")
	if len(got)!=1 {t.Fatalf("expected only executable call expression, got %#v",got)}
}

func TestAnalyzeIgnoresTypeOnlyNamedHelperImports(t *testing.T) {
	files := []SourceFile{
		{Path: "frontend/src/views/Orders.vue", Content: []byte("<script setup lang=\"ts\">\nimport { type OrderHelper } from '../api/orders'\nOrderHelper()\n</script>\n")},
		{Path: "frontend/src/api/orders.ts", Content: []byte("export function OrderHelper() {}")},
	}
	result := Analyze(files)
	for _, edge := range result.Edges {
		if edge.RelationType == "CALLS_FRONTEND_FUNCTION" {
			t.Fatalf("type-only import must not produce a runtime call edge: %#v", edge)
		}
	}
}

func TestAnalyzeKeepsRuntimeHelperWhenInlineTypeImportIsPresent(t *testing.T) {
	files := []SourceFile{
		{Path: "frontend/src/views/Orders.vue", Content: []byte("<script setup lang=\"ts\">\nimport { type OrderShape, getOrders as loadOrders } from '../api/orders'\nloadOrders()\n</script>\n")},
		{Path: "frontend/src/api/orders.ts", Content: []byte("export function getOrders() {}")},
	}
	result := Analyze(files)
	var componentKey, helperKey string
	for _, symbol := range result.Symbols {
		if symbol.Kind == "COMPONENT" {
			componentKey = symbol.Key
		}
		if symbol.Kind == "FUNCTION" && symbol.FilePath == "frontend/src/api/orders.ts" && symbol.Name == "getOrders" {
			helperKey = symbol.Key
		}
	}
	if componentKey == "" || helperKey == "" {
		t.Fatalf("expected Vue component and exported runtime helper symbols: %#v", result.Symbols)
	}
	var calls int
	for _, edge := range result.Edges {
		if edge.RelationType != "CALLS_FRONTEND_FUNCTION" {
			continue
		}
		if edge.SourceKey != componentKey || edge.TargetKey != helperKey || edge.Resolution != "RESOLVED" {
			t.Fatalf("inline type import must not disturb the runtime helper edge: %#v", edge)
		}
		if edge.Metadata["export_name"] != "getOrders" || edge.Metadata["local_name"] != "loadOrders" {
			t.Fatalf("expected aliased runtime import metadata, got %#v", edge.Metadata)
		}
		calls++
	}
	if calls != 1 {
		t.Fatalf("expected exactly one runtime helper call edge, got %d (edges=%#v)", calls, result.Edges)
	}
}


func TestAnalyzeAssignsAsyncFunctionAPICallsToFunctionScope(t *testing.T) {
	files := []SourceFile{
		{Path: "frontend/src/api/orders.ts", Content: []byte(
			"import axios from 'axios'\n" +
				"export async function refreshOrders() {\n" +
				"  return axios.get('/api/orders/refresh')\n" +
				"}\n",
		)},
	}
	result := Analyze(files)

	var functionKey string
	for _, symbol := range result.Symbols {
		if symbol.Kind == "FUNCTION" && symbol.FilePath == "frontend/src/api/orders.ts" && symbol.Name == "refreshOrders" {
			functionKey = symbol.Key
		}
	}
	if functionKey == "" {
		t.Fatalf("expected async named function symbol, got %#v", result.Symbols)
	}

	var functionDeclarations, apiCallOwnership int
	for _, edge := range result.Edges {
		switch edge.RelationType {
		case "DECLARES_FUNCTION":
			if edge.TargetKey == functionKey && edge.SourceKey == "file:frontend/src/api/orders.ts" && edge.Resolution == "RESOLVED" {
				functionDeclarations++
			}
		case "DECLARES_API_CALL":
			if edge.TargetKey != "" && edge.SourceKey == functionKey && edge.Resolution == "RESOLVED" {
				apiCallOwnership++
			}
		}
	}
	if functionDeclarations != 1 || apiCallOwnership != 1 {
		t.Fatalf("async function must declare one function scope owning its API call: declarations=%d ownership=%d edges=%#v", functionDeclarations, apiCallOwnership, result.Edges)
	}
}


func TestAnalyzeAssignsAsyncArrowAPICallsToFunctionScope(t *testing.T) {
	files := []SourceFile{
		{Path: "frontend/src/api/orders.ts", Content: []byte(
			"import axios from 'axios'\\n" +
				"export const refreshOrders = async () => {\\n" +
				"  return axios.get('/api/orders/refresh')\\n" +
				"}\\n",
		)},
	}
	result := Analyze(files)

	var functionKey string
	for _, symbol := range result.Symbols {
		if symbol.Kind == "FUNCTION" && symbol.FilePath == "frontend/src/api/orders.ts" && symbol.Name == "refreshOrders" {
			functionKey = symbol.Key
		}
	}
	if functionKey == "" {
		t.Fatalf("expected async arrow function symbol, got %#v", result.Symbols)
	}

	var functionDeclarations, apiCallOwnership int
	for _, edge := range result.Edges {
		switch edge.RelationType {
		case "DECLARES_FUNCTION":
			if edge.TargetKey == functionKey && edge.SourceKey == "file:frontend/src/api/orders.ts" && edge.Resolution == "RESOLVED" {
				functionDeclarations++
			}
		case "DECLARES_API_CALL":
			if edge.TargetKey != "" && edge.SourceKey == functionKey && edge.Resolution == "RESOLVED" {
				apiCallOwnership++
			}
		}
	}
	if functionDeclarations != 1 || apiCallOwnership != 1 {
		t.Fatalf("async arrow must declare one function scope owning its API call: declarations=%d ownership=%d edges=%#v", functionDeclarations, apiCallOwnership, result.Edges)
	}
}
