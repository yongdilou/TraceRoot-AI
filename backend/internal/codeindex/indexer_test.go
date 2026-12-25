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
	hasResolvedCall, hasRoute, hasRouteHandler := false, false, false
	for _, edge := range result.Edges {
		if edge.RelationType == "CALLS" && edge.TargetRef == "helper" && edge.Resolution == "RESOLVED" {
			hasResolvedCall = true
		}
		if edge.RelationType == "DECLARES_ROUTE" && edge.TargetRef == "GET /orders" {
			hasRoute = true
		}
		if edge.RelationType == "ROUTE_HANDLES" && edge.TargetRef == "Serve" && edge.Resolution == "RESOLVED" {
			hasRouteHandler = true
		}
	}
	if !hasResolvedCall {
		t.Fatalf("expected Go type checker to resolve helper call: %#v warnings=%#v", result.Edges, result.Warnings)
	}
	if !hasRoute {
		t.Fatalf("expected route declaration: %#v", result.Edges)
	}
	if !hasRouteHandler {
		t.Fatalf("expected route handler to resolve to Serve: %#v", result.Edges)
	}
}

func TestAnalyzeGoTypesResolvesCrossPackageFunctionsAndMethods(t *testing.T) {
	files := []SourceFile{
		{
			Path: "internal/mathx/calc.go",
			Content: []byte("package mathx\n" +
				"type Calc struct{}\n" +
				"func Add(a, b int) int { return a + b }\n" +
				"func (Calc) Multiply(a, b int) int { return a * b }\n" +
				"type Context struct{}\n" +
				"type OrderHandler struct{}\n" +
				"func (OrderHandler) GetOrders(*Context) {}\n"),
		},
		{
			Path: "service/compute.go",
			Content: []byte("package service\n" +
				"import \"example.com/app/internal/mathx\"\n" +
				"type Router struct{}\n" +
				"type HandlerFunc func(*mathx.Context)\n" +
				"func (Router) GET(string, HandlerFunc) {}\n" +
				"func Compute(c mathx.Calc) int { return mathx.Add(2, 3) + c.Multiply(4, 5) }\n" +
				"func Register(r Router, h mathx.OrderHandler) { r.GET(\"/orders\", h.GetOrders) }\n"),
		},
	}
	result := AnalyzeWithModule(files, "example.com/app")
	resolved := make(map[string]string)
	hasLocalImport := false
	for _, edge := range result.Edges {
		if edge.RelationType == "CALLS" && edge.Resolution == "RESOLVED" {
			resolved[edge.TargetRef] = edge.TargetKey
		}
		if edge.RelationType == "IMPORTS" && edge.TargetRef == "example.com/app/internal/mathx" && edge.Resolution == "RESOLVED" && edge.TargetKey != "" {
			hasLocalImport = true
		}
	}
	if !hasLocalImport {
		t.Fatalf("expected cross-package import edge: %#v", result.Edges)
	}
	if result.TypeCheckedPackages != 2 {
		t.Fatalf("expected both local packages to type-check, got %d warnings=%#v", result.TypeCheckedPackages, result.Warnings)
	}
	if len(resolved) != 3 {
		t.Fatalf("expected imported function, method and router call to resolve; got %#v warnings=%#v", resolved, result.Warnings)
	}
	var routeHandlerResolved bool
	for _, edge := range result.Edges {
		if edge.RelationType == "ROUTE_HANDLES" && edge.TargetRef == "h.GetOrders" && edge.Resolution == "RESOLVED" && strings.Contains(edge.TargetKey, "internal/mathx/calc.go") {
			routeHandlerResolved = true
		}
	}
	if !routeHandlerResolved {
		t.Fatalf("expected route-to-handler edge to resolve across packages: %#v", result.Edges)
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
		{Path: "one/one.go", Content: []byte("package one\nfunc Call() { helper() }\n")},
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


func TestAnalyzeExtractsFrontendAPICallsAndMatchesGinGroupRoute(t *testing.T) {
	files := []SourceFile{
		{
			Path: "frontend/src/orders.ts",
			Content: []byte("export async function loadOrder(id) { return fetch(\x60/api/v1/orders/\x24{id}\x60, { method: 'GET' }); }\n" +
				"export function updateOrder(id, body) { return request<CodePage<CodeSymbol>>(\x60/api/v1/orders/\x24{id}\x60, { method: 'POST', body }); }\n"),
		},
		{
			Path: "backend/routes.go",
			Content: []byte("package backend\n" +
				"type Router struct{}\n" +
				"type RouterGroup struct{}\n" +
				"func (Router) Group(string) RouterGroup { return RouterGroup{} }\n" +
				"func (RouterGroup) GET(string, func()) {}\n" +
				"func GetOrder() {}\n" +
				"func Register(r Router) { api := r.Group(\"/api/v1\"); api.GET(\"/orders/:orderID\", GetOrder) }\n"),
		},
	}
	result := AnalyzeWithModule(files, "example.com/traceroot")
	symbols := make(map[string]Symbol, len(result.Symbols))
	apiCallSymbols := 0
	for _, symbol := range result.Symbols {
		symbols[symbol.Key] = symbol
		if symbol.Kind == "API_CALL" {
			apiCallSymbols++
		}
	}
	apiCalls, resolvedMatches, unresolvedMatches := 0, 0, 0
	for _, edge := range result.Edges {
		switch edge.RelationType {
		case "CALLS_API":
			apiCalls++
			if symbols[edge.SourceKey].Kind != "API_CALL" {
				t.Fatalf("CALLS_API should originate at an API_CALL symbol: %#v", edge)
			}
			if edge.TargetRef != "GET /api/v1/orders/:param" && edge.TargetRef != "POST /api/v1/orders/:param" {
				t.Fatalf("unexpected frontend endpoint: %#v", edge)
			}
		case "MATCHES_ROUTE":
			switch edge.Resolution {
			case "RESOLVED":
				resolvedMatches++
				if edge.TargetRef != "GET /api/v1/orders/:orderID" {
					t.Fatalf("expected unique GET route match: %#v", edge)
				}
				if !strings.Contains(edge.TargetKey, "backend/routes.go") {
					t.Fatalf("route match should link to the backend registration symbol: %#v", edge)
				}
				if symbols[edge.SourceKey].Kind != "API_CALL" {
					t.Fatalf("route match must be anchored to a call-site symbol: %#v", edge)
				}
			case "UNRESOLVED":
				unresolvedMatches++
				if edge.TargetRef != "POST /api/v1/orders/:param" || edge.TargetKey != "" {
					t.Fatalf("POST without a backend declaration must remain unresolved: %#v", edge)
				}
			}
		}
	}
	if apiCalls != 2 || apiCallSymbols != 2 {
		t.Fatalf("expected two literal API call symbols and edges, symbols=%d edges=%d; edges=%#v", apiCallSymbols, apiCalls, result.Edges)
	}
	if resolvedMatches != 1 || unresolvedMatches != 1 {
		t.Fatalf("only GET should resolve while POST remains explicit unresolved: resolved=%d unresolved=%d; edges=%#v",
			resolvedMatches, unresolvedMatches, result.Edges)
	}
}

func TestAnalyzeDoesNotMatchRoutesWithDynamicGinGroupPrefix(t *testing.T) {
	files := []SourceFile{
		{Path: "frontend/orders.ts", Content: []byte("fetch('/orders');\n")},
		{Path: "backend/routes.go", Content: []byte("package backend\n" +
			"type Router struct{}\n" +
			"type RouterGroup struct{}\n" +
			"func (Router) Group(string) RouterGroup { return RouterGroup{} }\n" +
			"func (RouterGroup) GET(string, func()) {}\n" +
			"func GetOrder() {}\n" +
			"func Register(r Router, prefix string) { api := r.Group(prefix); api.GET(\"/orders\", GetOrder) }\n")},
	}
	result := Analyze(files)
	unresolved := false
	for _, edge := range result.Edges {
		if edge.RelationType != "MATCHES_ROUTE" {
			continue
		}
		if edge.Resolution != "UNRESOLVED" || edge.TargetKey != "" {
			t.Fatalf("dynamic group prefix must never be treated as a resolved route: %#v", edge)
		}
		unresolved = true
	}
	if !unresolved {
		t.Fatal("dynamic group prefix should leave the API-to-route relation explicitly unresolved")
	}
}


func TestAnalyzeDoesNotAssumeUnknownRouteGroupIsRootEngine(t *testing.T) {
	files := []SourceFile{
		{Path: "frontend/orders.ts", Content: []byte("fetch('/orders');\n")},
		{Path: "backend/routes.go", Content: []byte("package backend\n" +
			"type Engine struct{}\n" +
			"type RouterGroup struct{}\n" +
			"func (RouterGroup) GET(string, func()) {}\n" +
			"func GetOrder() {}\n" +
			"func Register(group RouterGroup) { group.GET(\"/orders\", GetOrder) }\n")},
	}
	result := Analyze(files)
	unresolved := false
	for _, edge := range result.Edges {
		if edge.RelationType != "MATCHES_ROUTE" {
			continue
		}
		if edge.Resolution != "UNRESOLVED" || edge.TargetKey != "" {
			t.Fatalf("an externally supplied route group must never be treated as a root engine: %#v", edge)
		}
		unresolved = true
	}
	if !unresolved {
		t.Fatal("unknown route receiver should leave the API-to-route relation explicitly unresolved")
	}
}

func TestAnalyzeRecognizesGinEngineParameterAsRootRouteReceiver(t *testing.T) {
	files := []SourceFile{
		{Path: "frontend/orders.ts", Content: []byte("fetch('/orders');\n")},
		{Path: "backend/routes.go", Content: []byte("package backend\n" +
			"type Engine struct{}\n" +
			"func (Engine) GET(string, func()) {}\n" +
			"func GetOrder() {}\n" +
			"func Register(router Engine) { router.GET(\"/orders\", GetOrder) }\n")},
	}
	result := Analyze(files)
	var found bool
	for _, edge := range result.Edges {
		if edge.RelationType == "MATCHES_ROUTE" && edge.Resolution == "RESOLVED" && edge.TargetRef == "GET /orders" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected a known root Engine parameter to match: %#v", result.Edges)
	}
}


func TestAnalyzeGoExtractsStaticSQLOperationsWithoutStoringRawSQL(t *testing.T) {
	source := SourceFile{
		Path: "internal/order/repository.go",
		Content: []byte("package order\n" +
			"const listSQL = \"SELECT id, total FROM \\x60orders\\x60 JOIN \\x60order_items\\x60 ON order_items.order_id = orders.id\"\n" +
			"type Repository struct { db DB }\n" +
			"type DB interface { Query(string, ...any) (Rows, error); Exec(string, ...any) (Result, error) }\n" +
			"type Rows interface{}\n" +
			"type Result interface{}\n" +
			"func (r *Repository) List() { _, _ = r.db.Query(listSQL) }\n" +
			"func (r *Repository) Update(id string) { _, _ = r.db.Exec(\"UPDATE orders SET status = ? WHERE id = ?\", id, id) }\n"),
	}
	result := Analyze([]SourceFile{source})
	var reads, writes int
	var readTables, writeTables bool
	for _, symbol := range result.Symbols {
		if symbol.Kind != "SQL_OPERATION" {
			continue
		}
		switch symbol.Name {
		case "SELECT":
			reads++
			readTables = strings.Contains(symbol.Signature, "orders") && strings.Contains(symbol.Signature, "order_items")
		case "UPDATE":
			writes++
			writeTables = strings.Contains(symbol.Signature, "orders")
		}
		if strings.Contains(symbol.Signature, "SELECT id, total") || strings.Contains(symbol.Signature, "status = ?") {
			t.Fatalf("raw SQL text must not be stored in a symbol signature: %#v", symbol)
		}
		if _, ok := symbol.Metadata["statement_sha256"].(string); !ok {
			t.Fatalf("SQL operation must carry a statement hash: %#v", symbol.Metadata)
		}
	}
	if reads != 1 || writes != 1 || !readTables || !writeTables {
		t.Fatalf("expected summarized SELECT/UPDATE operations with tables; reads=%d writes=%d symbols=%#v", reads, writes, result.Symbols)
	}
	executes := 0
	for _, edge := range result.Edges {
		if edge.RelationType == "EXECUTES_SQL" && edge.Resolution == "RESOLVED" && edge.TargetKey != "" {
			executes++
		}
	}
	if executes != 2 {
		t.Fatalf("expected two resolved EXECUTES_SQL edges, got %d edges=%#v", executes, result.Edges)
	}
}

func TestAnalyzeGoDoesNotInferDynamicSQLExpressions(t *testing.T) {
	result := Analyze([]SourceFile{{Path: "repository.go", Content: []byte("package repo\n" +
		"func (r *Repository) Query(name string) { _, _ = r.db.Query(\"SELECT * FROM \" + name) }\n")}})
	for _, symbol := range result.Symbols {
		if symbol.Kind == "SQL_OPERATION" {
			t.Fatalf("dynamic SQL concatenation must not be promoted to a concrete table operation: %#v", symbol)
		}
	}
}


func TestAnalyzeProtoBuildsServiceRPCAndMessageContracts(t *testing.T) {
	result := Analyze([]SourceFile{{Path: "api/orders.proto", Content: []byte(
		"syntax = \"proto3\";\npackage acme.orders;\n" +
			"service OrderService {\n" +
			"rpc GetOrder(GetOrderRequest) returns (GetOrderResponse);\n" +
			"rpc WatchOrders(stream WatchOrdersRequest) returns (stream WatchOrdersResponse);\n" +
			"}\n" +
			"message GetOrderRequest { string id = 1; }\nmessage GetOrderResponse {}\n" +
			"message WatchOrdersRequest {}\nmessage WatchOrdersResponse {}\n",
	)}})
	rpcs, messages := map[string]Symbol{}, map[string]bool{}
	for _, sym := range result.Symbols {
		if sym.Kind == "PROTO_RPC" { rpcs[sym.Name] = sym }
		if sym.Kind == "PROTO_MESSAGE" { messages[sym.Name] = true }
	}
	if len(rpcs) != 2 || len(messages) != 4 {
		t.Fatalf("expected 2 RPCs/4 messages, got %#v %#v warnings=%#v", rpcs, messages, result.Warnings)
	}
	requests, responses := 0, 0
	for _, edge := range result.Edges {
		if edge.RelationType == "RPC_REQUEST" && edge.Resolution == "RESOLVED" && edge.TargetKey != "" { requests++ }
		if edge.RelationType == "RPC_RESPONSE" && edge.Resolution == "RESOLVED" && edge.TargetKey != "" { responses++ }
	}
	if requests != 2 || responses != 2 { t.Fatalf("request/response references were not resolved: %#v", result.Edges) }
	watch := rpcs["WatchOrders"]
	if watch.Metadata["client_streaming"] != true || watch.Metadata["server_streaming"] != true {
		t.Fatalf("streaming semantics were not retained: %#v", watch.Metadata)
	}
}

func TestAnalyzeLinksGeneratedGRPCClientAndServerInterfaces(t *testing.T) {
	files := []SourceFile{
		{Path: "api/inventory.proto", Content: []byte("syntax = \"proto3\"; package stock;\nservice InventoryService { rpc GetItem(GetItemRequest) returns (GetItemResponse); }\nmessage Context {}\nmessage GetItemRequest {}\nmessage GetItemResponse {}\n")},
		{Path: "gen/inventory_grpc.pb.go", Content: []byte(
			"package gen\n" +
			"type InventoryServiceClient interface { GetItem(ctx context.Context, in *pb.GetItemRequest, opts ...grpc.CallOption) (*pb.GetItemResponse, error) }\n" +
			"type InventoryServiceServer interface { GetItem(context.Context, *pb.GetItemRequest) (*pb.GetItemResponse, error) }\n",
		)},
	}
	result := Analyze(files)
	client, server, resolved := false, false, 0
	for _, sym := range result.Symbols {
		if sym.Kind == "GRPC_CLIENT_METHOD" && sym.Name == "GetItem" { client = true }
		if sym.Kind == "GRPC_SERVER_METHOD" && sym.Name == "GetItem" { server = true }
	}
	for _, edge := range result.Edges {
		if (edge.RelationType == "DECLARES_GRPC_CLIENT_RPC" || edge.RelationType == "DECLARES_GRPC_SERVER_RPC") &&
			edge.Resolution == "RESOLVED" && edge.TargetKey != "" { resolved++ }
	}
	if !client || !server || resolved != 2 {
		t.Fatalf("expected both generated interface links, client=%v server=%v resolved=%d symbols=%#v edges=%#v warnings=%#v",
			client, server, resolved, result.Symbols, result.Edges, result.Warnings)
	}
}

func TestAnalyzeDoesNotResolveMismatchedGRPCMessageShapes(t *testing.T) {
	files := []SourceFile{
		{Path: "api/inventory.proto", Content: []byte("syntax = \"proto3\"; package stock;\nservice InventoryService { rpc GetItem(GetItemRequest) returns (GetItemResponse); }\nmessage GetItemRequest {}\nmessage GetItemResponse {}\n")},
		{Path: "gen/inventory_grpc.pb.go", Content: []byte("package gen\ntype InventoryServiceServer interface { GetItem(*DifferentRequest) (*GetItemResponse, error) }\n")},
	}
	result := Analyze(files)
	for _, edge := range result.Edges {
		if edge.RelationType == "DECLARES_GRPC_SERVER_RPC" && edge.Resolution == "RESOLVED" {
			t.Fatalf("mismatched request/response types must remain unresolved: %#v", edge)
		}
	}
}


func TestAnalyzeProtoDoesNotResolveSimpleTypesAcrossPackages(t *testing.T) {
	result := Analyze([]SourceFile{
		{Path: "api/orders.proto", Content: []byte("syntax = \"proto3\"; package orders; service Orders { rpc Get(Shared) returns (Shared); }")},
		{Path: "api/common.proto", Content: []byte("syntax = \"proto3\"; package common; message Shared {}")},
	})
	for _, edge := range result.Edges {
		if (edge.RelationType == "RPC_REQUEST" || edge.RelationType == "RPC_RESPONSE") && edge.Resolution == "RESOLVED" {
			t.Fatalf("an unqualified RPC type must not resolve to a different package: %#v", edge)
		}
	}
}

func TestGeneratedGRPCLinksRequireUniqueMessageNames(t *testing.T) {
	files := []SourceFile{
		{Path: "api/a.proto", Content: []byte("syntax = \"proto3\"; package a; service InventoryService { rpc Get(GetRequest) returns (GetResponse); } message GetRequest {} message GetResponse {}")},
		{Path: "api/b.proto", Content: []byte("syntax = \"proto3\"; package b; service OtherInventoryService { rpc Get(GetRequest) returns (GetResponse); } message GetRequest {} message GetResponse {}")},
		{Path: "gen/inventory_grpc.pb.go", Content: []byte("package gen\ntype InventoryServiceServer interface { Get(context.Context, *pb.GetRequest) (*pb.GetResponse, error) }")},
	}
	result := Analyze(files)
	for _, edge := range result.Edges {
		if edge.RelationType == "DECLARES_GRPC_SERVER_RPC" && edge.Resolution == "RESOLVED" {
			t.Fatalf("duplicate simple message names must not produce a resolved generated gRPC link: %#v", edge)
		}
	}
}
