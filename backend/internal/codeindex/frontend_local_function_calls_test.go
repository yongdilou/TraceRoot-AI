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

func TestAnalyzeAssignsNestedNamedFunctionCallToInnermostCaller(t *testing.T) {
	files := []SourceFile{
		{
			Path: "frontend/src/api/orders.ts",
			Content: []byte(
				"function fetchOrder() {}\n" +
					"export function loadOrders() {\n" +
					"  function normalizeOrder() {\n" +
					"    return fetchOrder()\n" +
					"  }\n" +
					"  return normalizeOrder()\n" +
					"}\n",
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
	if len(functionsByName["fetchOrder"]) != 1 || len(functionsByName["loadOrders"]) != 1 ||
		len(functionsByName["normalizeOrder"]) != 1 {
		t.Fatalf("expected three uniquely named function symbols: %#v", functionsByName)
	}

	fetchOrderKey := functionsByName["fetchOrder"][0].Key
	loadOrdersKey := functionsByName["loadOrders"][0].Key
	normalizeOrderKey := functionsByName["normalizeOrder"][0].Key

	var fetchCall, normalizeCall int
	for _, edge := range result.Edges {
		if edge.RelationType != "CALLS_FRONTEND_FUNCTION" {
			continue
		}
		switch edge.TargetRef {
		case "fetchOrder":
			if edge.SourceKey != normalizeOrderKey || edge.TargetKey != fetchOrderKey || edge.Resolution != "RESOLVED" {
				t.Fatalf("nested call must belong to the innermost named caller: %#v", edge)
			}
			fetchCall++
		case "normalizeOrder":
			if edge.SourceKey != loadOrdersKey || edge.TargetKey != normalizeOrderKey || edge.Resolution != "RESOLVED" {
				t.Fatalf("outer call must belong to the outer named caller: %#v", edge)
			}
			normalizeCall++
		default:
			t.Fatalf("unexpected local function call edge: %#v", edge)
		}
	}
	if fetchCall != 1 || normalizeCall != 1 {
		t.Fatalf("expected one nested and one outer call edge, got nested=%d outer=%d edges=%#v", fetchCall, normalizeCall, result.Edges)
	}
}

func TestAnalyzeRetainsEmptyNamedFunctionAsCallTarget(t *testing.T) {
	files := []SourceFile{{
		Path: "frontend/src/api/orders.ts",
		Content: []byte(
			"function noop() {}\n" +
				"export function loadOrders() { return noop() }\n",
		),
	}}
	result := Analyze(files)

	functionsByName := make(map[string][]Symbol)
	for _, symbol := range result.Symbols {
		if symbol.Kind == "FUNCTION" && symbol.FilePath == "frontend/src/api/orders.ts" {
			functionsByName[symbol.Name] = append(functionsByName[symbol.Name], symbol)
		}
	}
	if len(functionsByName["noop"]) != 1 || len(functionsByName["loadOrders"]) != 1 {
		t.Fatalf("expected both empty target and non-empty caller symbols: %#v", functionsByName)
	}

	var calls int
	for _, edge := range result.Edges {
		if edge.RelationType != "CALLS_FRONTEND_FUNCTION" || edge.TargetRef != "noop" {
			continue
		}
		if edge.SourceKey != functionsByName["loadOrders"][0].Key ||
			edge.TargetKey != functionsByName["noop"][0].Key || edge.Resolution != "RESOLVED" {
			t.Fatalf("empty named function must remain a resolved call target: %#v", edge)
		}
		calls++
	}
	if calls != 1 {
		t.Fatalf("expected one resolved call to empty function, got %d edges=%#v", calls, result.Edges)
	}
}

func TestAnalyzeRetainsEmptyNamedArrowFunctionAsCallTarget(t *testing.T) {
	files := []SourceFile{{
		Path: "frontend/src/api/orders.ts",
		Content: []byte(
			"const noop = () => {}\n" +
				"export function loadOrders() { return noop() }\n",
		),
	}}
	result := Analyze(files)

	functionsByName := make(map[string][]Symbol)
	for _, symbol := range result.Symbols {
		if symbol.Kind == "FUNCTION" && symbol.FilePath == "frontend/src/api/orders.ts" {
			functionsByName[symbol.Name] = append(functionsByName[symbol.Name], symbol)
		}
	}
	if len(functionsByName["noop"]) != 1 || len(functionsByName["loadOrders"]) != 1 {
		t.Fatalf("expected empty arrow target and non-empty caller symbols: %#v", functionsByName)
	}

	var calls int
	for _, edge := range result.Edges {
		if edge.RelationType != "CALLS_FRONTEND_FUNCTION" || edge.TargetRef != "noop" {
			continue
		}
		if edge.SourceKey != functionsByName["loadOrders"][0].Key ||
			edge.TargetKey != functionsByName["noop"][0].Key || edge.Resolution != "RESOLVED" {
			t.Fatalf("empty named arrow must remain a resolved call target: %#v", edge)
		}
		calls++
	}
	if calls != 1 {
		t.Fatalf("expected one resolved call to empty arrow function, got %d edges=%#v", calls, result.Edges)
	}
}


func TestAnalyzeKeepsDuplicateEmptyArrowTargetsAmbiguous(t *testing.T) {
	files := []SourceFile{{
		Path: "frontend/src/api/orders.ts",
		Content: []byte(
			"const noop = () => {}\n" +
				"const noop = () => {}\n" +
				"export function loadOrders() { return noop() }\n",
		),
	}}
	result := Analyze(files)

	functionsByName := make(map[string][]Symbol)
	for _, symbol := range result.Symbols {
		if symbol.Kind == "FUNCTION" && symbol.FilePath == "frontend/src/api/orders.ts" {
			functionsByName[symbol.Name] = append(functionsByName[symbol.Name], symbol)
		}
	}
	if len(functionsByName["noop"]) != 2 || len(functionsByName["loadOrders"]) != 1 {
		t.Fatalf("expected two empty arrow candidates and one caller: %#v", functionsByName)
	}

	var calls int
	for _, edge := range result.Edges {
		if edge.RelationType != "CALLS_FRONTEND_FUNCTION" || edge.TargetRef != "noop" {
			continue
		}
		if edge.SourceKey != functionsByName["loadOrders"][0].Key ||
			edge.TargetKey != "" || edge.Resolution != "AMBIGUOUS" ||
			edge.Metadata["candidate_count"] != 2 {
			t.Fatalf("duplicate empty arrow targets must remain ambiguous: %#v", edge)
		}
		calls++
	}
	if calls != 1 {
		t.Fatalf("expected one ambiguous call to duplicate empty arrows, got %d edges=%#v", calls, result.Edges)
	}
}


func TestAnalyzeAssignsThreeLevelNestedCallsToInnermostCallers(t *testing.T) {
	files := []SourceFile{{
		Path: "frontend/src/api/orders.ts",
		Content: []byte(
			"function fetchOrder() {}\n" +
				"export function loadOrders() {\n" +
					"  function normalizeOrders() {\n" +
						"    function selectOrder() { return fetchOrder() }\n" +
						"    return selectOrder()\n" +
					"}\n" +
				"  return normalizeOrders()\n" +
				"}\n",
		),
	}}
	result := Analyze(files)

	functionsByName := make(map[string][]Symbol)
	for _, symbol := range result.Symbols {
		if symbol.Kind == "FUNCTION" && symbol.FilePath == "frontend/src/api/orders.ts" {
			functionsByName[symbol.Name] = append(functionsByName[symbol.Name], symbol)
		}
	}
	for _, name := range []string{"fetchOrder", "loadOrders", "normalizeOrders", "selectOrder"} {
		if len(functionsByName[name]) != 1 {
			t.Fatalf("expected one %s function symbol, got %#v", name, functionsByName[name])
		}
	}

	expected := map[string]string{
		"fetchOrder":     functionsByName["selectOrder"][0].Key,
		"selectOrder":    functionsByName["normalizeOrders"][0].Key,
		"normalizeOrders": functionsByName["loadOrders"][0].Key,
	}
	seen := make(map[string]int)
	for _, edge := range result.Edges {
		if edge.RelationType != "CALLS_FRONTEND_FUNCTION" {
			continue
		}
		caller, ok := expected[edge.TargetRef]
		if !ok {
			t.Fatalf("unexpected local function call edge: %#v", edge)
		}
		if edge.SourceKey != caller || edge.TargetKey != functionsByName[edge.TargetRef][0].Key || edge.Resolution != "RESOLVED" {
			t.Fatalf("three-level nested call must belong to its immediate named caller: %#v", edge)
		}
		seen[edge.TargetRef]++
	}
	for target := range expected {
		if seen[target] != 1 {
			t.Fatalf("expected exactly one call to %s, got %d edges=%#v", target, seen[target], result.Edges)
		}
	}
}

func TestAnalyzeKeepsDirectCallBeforeUnknownCallbackBoundary(t *testing.T) {
	files := []SourceFile{{
		Path: "frontend/src/api/orders.ts",
		Content: []byte(
			"function fetchOrder() {}\n" +
				"export function loadOrders() {\n" +
					"  const order = fetchOrder()\n" +
					"  register(() => fetchOrder())\n" +
					"  return order\n" +
				"}\n",
		),
	}}
	result := Analyze(files)

	functionsByName := make(map[string][]Symbol)
	for _, symbol := range result.Symbols {
		if symbol.Kind == "FUNCTION" && symbol.FilePath == "frontend/src/api/orders.ts" {
			functionsByName[symbol.Name] = append(functionsByName[symbol.Name], symbol)
		}
	}
	if len(functionsByName["fetchOrder"]) != 1 || len(functionsByName["loadOrders"]) != 1 {
		t.Fatalf("expected unique caller and target symbols: %#v", functionsByName)
	}

	var calls int
	for _, edge := range result.Edges {
		if edge.RelationType != "CALLS_FRONTEND_FUNCTION" || edge.TargetRef != "fetchOrder" {
			continue
		}
		if edge.SourceKey != functionsByName["loadOrders"][0].Key ||
			edge.TargetKey != functionsByName["fetchOrder"][0].Key ||
			edge.Resolution != "RESOLVED" {
			t.Fatalf("direct call before unknown callback must retain its proven caller: %#v", edge)
		}
		if edge.LineNumber != 3 {
			t.Fatalf("expected only the direct callsite before callback on line 3, got %#v", edge)
		}
		calls++
	}
	if calls != 1 {
		t.Fatalf("expected exactly one confirmed pre-callback call; callback-internal call must remain unmodeled, got %d edges=%#v", calls, result.Edges)
	}
}


func TestAnalyzeKeepsNamedNestedScopeAfterUnknownCallbackBoundary(t *testing.T) {
	files := []SourceFile{{
		Path: "frontend/src/api/orders.ts",
		Content: []byte(
			"function fetchOrder() {}\n" +
				"export function loadOrders() {\n" +
				"  register(() => fetchOrder())\n" +
				"  function normalizeOrder() {\n" +
				"    return fetchOrder()\n" +
				"  }\n" +
				"  return normalizeOrder()\n" +
				"}\n",
		),
	}}
	result := Analyze(files)

	functionsByName := make(map[string][]Symbol)
	for _, symbol := range result.Symbols {
		if symbol.Kind == "FUNCTION" && symbol.FilePath == "frontend/src/api/orders.ts" {
			functionsByName[symbol.Name] = append(functionsByName[symbol.Name], symbol)
		}
	}
	if len(functionsByName["fetchOrder"]) != 1 || len(functionsByName["loadOrders"]) != 1 ||
		len(functionsByName["normalizeOrder"]) != 1 {
		t.Fatalf("expected unique outer, nested and target functions: %#v", functionsByName)
	}

	var calls int
	for _, edge := range result.Edges {
		if edge.RelationType != "CALLS_FRONTEND_FUNCTION" {
			continue
		}
		if edge.TargetRef != "fetchOrder" ||
			edge.SourceKey != functionsByName["normalizeOrder"][0].Key ||
			edge.TargetKey != functionsByName["fetchOrder"][0].Key ||
			edge.Resolution != "RESOLVED" {
			t.Fatalf("a recognized nested named scope after an unknown callback must retain only its own proven call: %#v", edge)
		}
		calls++
	}
	if calls != 1 {
		t.Fatalf("expected exactly one nested-scope call; outer and callback calls must remain unconfirmed, got %d edges=%#v", calls, result.Edges)
	}
}

func TestAnalyzeKeepsNamedArrowScopeAfterUnknownCallbackBoundary(t *testing.T) {
	files := []SourceFile{{
		Path: "frontend/src/api/orders.ts",
		Content: []byte(
			"function fetchOrder() {}\n" +
				"export function loadOrders() {\n" +
					"  register(() => fetchOrder())\n" +
					"  const normalizeOrder = () => {\n" +
						"    return fetchOrder()\n" +
					"}\n" +
					"  return normalizeOrder()\n" +
				"}\n",
		),
	}}
	result := Analyze(files)

	functionsByName := make(map[string][]Symbol)
	for _, symbol := range result.Symbols {
		if symbol.Kind == "FUNCTION" && symbol.FilePath == "frontend/src/api/orders.ts" {
			functionsByName[symbol.Name] = append(functionsByName[symbol.Name], symbol)
		}
	}
	if len(functionsByName["fetchOrder"]) != 1 || len(functionsByName["loadOrders"]) != 1 ||
		len(functionsByName["normalizeOrder"]) != 1 {
		t.Fatalf("expected unique outer, named arrow and target functions: %#v", functionsByName)
	}

	var calls int
	for _, edge := range result.Edges {
		if edge.RelationType != "CALLS_FRONTEND_FUNCTION" || edge.TargetRef != "fetchOrder" {
			continue
		}
		if edge.SourceKey != functionsByName["normalizeOrder"][0].Key ||
			edge.TargetKey != functionsByName["fetchOrder"][0].Key ||
			edge.Resolution != "RESOLVED" {
			t.Fatalf("recognized named arrow scope must retain its own proven call after an unknown outer callback: %#v", edge)
		}
		calls++
	}
	if calls != 1 {
		t.Fatalf("expected exactly one call from the named arrow; outer and callback calls must remain unconfirmed, got %d edges=%#v", calls, result.Edges)
	}
}


func TestAnalyzeKeepsOnlyPreCallbackCallsInNamedArrowScope(t *testing.T) {
	files := []SourceFile{{
		Path: "frontend/src/api/orders.ts",
		Content: []byte(
			"function fetchOrder() {}\n" +
				"export function loadOrders() {\n" +
				"  const normalizeOrder = () => {\n" +
				"    fetchOrder()\n" +
				"    register(() => fetchOrder())\n" +
				"    return fetchOrder()\n" +
				"  }\n" +
				"  return normalizeOrder()\n" +
				"}\n",
		),
	}}
	result := Analyze(files)

	functionsByName := make(map[string][]Symbol)
	for _, symbol := range result.Symbols {
		if symbol.Kind == "FUNCTION" && symbol.FilePath == "frontend/src/api/orders.ts" {
			functionsByName[symbol.Name] = append(functionsByName[symbol.Name], symbol)
		}
	}
	if len(functionsByName["fetchOrder"]) != 1 || len(functionsByName["loadOrders"]) != 1 ||
		len(functionsByName["normalizeOrder"]) != 1 {
		t.Fatalf("expected unique outer, named arrow and target functions: %#v", functionsByName)
	}

	var calls int
	for _, edge := range result.Edges {
		if edge.RelationType != "CALLS_FRONTEND_FUNCTION" || edge.TargetRef != "fetchOrder" {
			continue
		}
		if edge.SourceKey != functionsByName["normalizeOrder"][0].Key ||
			edge.TargetKey != functionsByName["fetchOrder"][0].Key ||
			edge.Resolution != "RESOLVED" || edge.LineNumber != 4 {
			t.Fatalf("only the direct call before the unknown callback may retain proven ownership: %#v", edge)
		}
		calls++
	}
	if calls != 1 {
		t.Fatalf("expected exactly one confirmed pre-callback call; callback-internal and post-callback calls must remain unconfirmed, got %d edges=%#v", calls, result.Edges)
	}
}


func TestAnalyzeDoesNotAttributeCallsInsideNestedAnonymousCallbacks(t *testing.T) {
	files := []SourceFile{{
		Path: "frontend/src/api/orders.ts",
		Content: []byte(
			"function fetchOrder() {}\n" +
				"export function loadOrders() {\n" +
				"  const normalizeOrder = () => {\n" +
				"    register(() => {\n" +
				"      register(() => fetchOrder())\n" +
				"    })\n" +
				"  }\n" +
				"  return normalizeOrder()\n" +
				"}\n",
		),
	}}
	result := Analyze(files)

	for _, edge := range result.Edges {
		if edge.RelationType == "CALLS_FRONTEND_FUNCTION" && edge.TargetRef == "fetchOrder" {
			t.Fatalf("calls inside nested anonymous callbacks must not be attributed to the named arrow without modeled callback ownership: %#v", edge)
		}
	}
}


func TestAnalyzeKeepsPostNestedCallbackCallUnconfirmed(t *testing.T) {
	files := []SourceFile{{
		Path: "frontend/src/api/orders.ts",
		Content: []byte(
			"function fetchOrder() {}\n" +
				"export function loadOrders() {\n" +
					"  const normalizeOrder = () => {\n" +
						"    register(() => {\n" +
							"      register(() => fetchOrder())\n" +
						"    })\n" +
					"    return fetchOrder()\n" +
					"  }\n" +
				"}\n",
		),
	}}
	result := Analyze(files)

	for _, edge := range result.Edges {
		if edge.RelationType == "CALLS_FRONTEND_FUNCTION" && edge.TargetRef == "fetchOrder" {
			t.Fatalf("a call after nested unmodeled callbacks must remain unconfirmed: %#v", edge)
		}
	}
}
func TestAnalyzeDoesNotAttributeNamedFunctionDeclaredInsideUnknownCallback(t *testing.T) {
	files := []SourceFile{{
		Path: "frontend/src/api/orders.ts",
		Content: []byte(
			"function fetchOrder() {}\n" +
				"export function loadOrders() {\n" +
					"  register(() => {\n" +
						"    function processOrder() { return fetchOrder() }\n" +
						"  })\n" +
					"}\n",
		),
	}}
	result := Analyze(files)

	for _, edge := range result.Edges {
		if edge.RelationType == "CALLS_FRONTEND_FUNCTION" && edge.TargetRef == "fetchOrder" {
			t.Fatalf("a named function declared inside an unmodeled anonymous callback must not create a confirmed call edge: %#v", edge)
		}
	}
}


func TestAnalyzeDoesNotAttributeNamedFunctionDeclaredInsideAnonymousFunctionCallback(t *testing.T) {
	files := []SourceFile{{
		Path: "frontend/src/api/orders.ts",
		Content: []byte(
			"function fetchOrder() {}\\n" +
				"export function loadOrders() {\\n" +
				"  register(function () {\\n" +
				"    function processOrder() { return fetchOrder() }\\n" +
				"  })\\n" +
				"}\\n",
		),
	}}
	result := Analyze(files)

	for _, edge := range result.Edges {
		if edge.RelationType == "CALLS_FRONTEND_FUNCTION" && edge.TargetRef == "fetchOrder" {
			t.Fatalf("a named function declared inside an anonymous function callback must not create a confirmed call edge: %#v", edge)
		}
	}
}
