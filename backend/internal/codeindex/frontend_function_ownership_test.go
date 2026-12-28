package codeindex

import "testing"

func TestAnalyzeAssignsAPICallsToUniqueNamedFunctionScopes(t *testing.T) {
	files := []SourceFile{
		{Path:"frontend/src/views/Orders.vue", Content:[]byte("<script setup>\nfunction loadPage() {\n  fetch('/api/page')\n}\nfetch('/api/top-level')\n</script>\n")},
		{Path:"frontend/src/api/orders.ts", Content:[]byte(
			"export function getOrders() {\n  return axios.get('/api/orders')\n}\n" +
			"export const getDetails = () => { return axios.get('/api/details') }\n" +
			"export const getSummary = () => axios.get('/api/summary')\n" +
			"export function outer() {\n  function inner() { return axios.get('/api/inner') }\n  return axios.get('/api/outer')\n}\n" +
			"export function withAnonymousCallback() {\n  register(() => axios.get('/api/anonymous'))\n  return axios.get('/api/after-callback')\n}\n" +
			"export function typedReturn(): { ok: boolean } { return axios.get('/api/typed') }\n",
		)},
	}
	result := Analyze(files)

	functions := make(map[string]Symbol)
	for _, symbol := range result.Symbols {
		if symbol.Kind == "FUNCTION" { functions[symbol.Name] = symbol }
	}
	if functions["getOrders"].Key == "" || functions["getDetails"].Key == "" || functions["getSummary"].Key == "" ||
		functions["outer"].Key == "" || functions["inner"].Key == "" || functions["loadPage"].Key == "" {
		t.Fatalf("expected named frontend function symbols: %#v", functions)
	}

	owners := make(map[string]string)
	callPaths := make(map[string]string)
	declaredFunctions := make(map[string]bool)
	for _, edge := range result.Edges {
		switch edge.RelationType {
		case "DECLARES_API_CALL":
			owners[edge.TargetRef] = edge.SourceKey
		case "DECLARES_FUNCTION":
			declaredFunctions[edge.SourceKey+"->"+edge.TargetKey] = true
		}
	}
	for _, symbol := range result.Symbols {
		if symbol.Kind == "API_CALL" { callPaths[symbol.Signature] = symbol.Key }
	}
	assertOwner := func(signature, want string) {
		t.Helper()
		if callPaths[signature] == "" || owners[signature] != want {
			t.Fatalf("unexpected owner for %s: got=%s want=%s owners=%#v", signature, owners[signature], want, owners)
		}
	}
	componentKey := "vue:frontend/src/views/Orders.vue:COMPONENT:Orders"
	assertOwner("GET /api/page", functions["loadPage"].Key)
	assertOwner("GET /api/top-level", componentKey)
	assertOwner("GET /api/orders", functions["getOrders"].Key)
	assertOwner("GET /api/details", functions["getDetails"].Key)
	assertOwner("GET /api/summary", functions["getSummary"].Key)
	assertOwner("GET /api/inner", functions["inner"].Key)
	assertOwner("GET /api/outer", functions["outer"].Key)
	assertOwner("GET /api/anonymous", "file:frontend/src/api/orders.ts")
	assertOwner("GET /api/after-callback", "file:frontend/src/api/orders.ts")
	assertOwner("GET /api/typed", "file:frontend/src/api/orders.ts")

	if !declaredFunctions[componentKey+"->"+functions["loadPage"].Key] {
		t.Fatalf("Vue component must declare its recognized function: %#v", declaredFunctions)
	}
	if !declaredFunctions["file:frontend/src/api/orders.ts->"+functions["getOrders"].Key] {
		t.Fatalf("API module must declare its recognized helper function: %#v", declaredFunctions)
	}
}

func TestFrontendFunctionScopesIgnoreCommentAndStringDecoys(t *testing.T) {
	content := "// function fake() { fetch('/api/comment') }\n" +
		"const text = \"function fakeString() { fetch('/api/string') }\"\n" +
		"function real() { return axios.get('/api/real') }"
	symbols, _, _ := analyzeTSLike("frontend/src/api/sample.ts", content, "TS", 0)
	scopes := frontendFunctionScopes("frontend/src/api/sample.ts", content, "TS", 0, symbols)
	if len(scopes) != 1 || scopes[0].name != "real" {
		t.Fatalf("only the real declaration should have a scope: %#v", scopes)
	}
}
