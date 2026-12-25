package codeindex

import "testing"

func TestAnalyzeExtractsVueRouterLazyAndImportedComponents(t *testing.T) {
	files := []SourceFile{
		{
			Path: "frontend/src/router/index.ts",
			Content: []byte(
				"import Orders from '../views/Orders.vue';\n" +
					"const routes = [\n" +
					"  { path: '/orders', name: 'orders', component: () => import('../views/Orders.vue'), children: [\n" +
					"    { path: ':id', name: 'order-detail', component: () => import('../views/OrderDetails.vue') }\n" +
					"  ] },\n" +
					"  { path: '/legacy', component: Orders },\n" +
					"  { path: dynamicPath, component: () => import(componentPath) }\n" +
					"]; \n" +
					"const example = \"const routes = [{ path: '/fake', component: Fake }]\";\n" +
					"// const routes = [{ path: '/commented', component: Commented }];\n",
			),
		},
		{Path: "frontend/src/views/Orders.vue", Content: []byte("<template><div>orders</div></template>")},
		{Path: "frontend/src/views/OrderDetails.vue", Content: []byte("<template><div>order detail</div></template>")},
	}
	result := Analyze(files)
	var routeCount, resolved, unresolved int
	seenPaths := map[string]bool{}
	for _, symbol := range result.Symbols {
		if symbol.Kind != "FRONTEND_ROUTE" { continue }
		routeCount++
		if value, ok := symbol.Metadata["route_path"].(string); ok { seenPaths[value] = true }
	}
	for _, edge := range result.Edges {
		if edge.RelationType != "ROUTES_TO_COMPONENT" { continue }
		if edge.Resolution == "RESOLVED" {
			resolved++
			if edge.TargetKey == "" { t.Fatalf("resolved component edge lacks target key: %#v", edge) }
		} else {
			unresolved++
		}
	}
	if routeCount != 4 {
		t.Fatalf("expected four route declarations including the dynamic route, got %d; symbols=%#v", routeCount, result.Symbols)
	}
	if resolved != 3 || unresolved != 1 {
		t.Fatalf("expected three uniquely resolved components and one dynamic unresolved component, got resolved=%d unresolved=%d edges=%#v", resolved, unresolved, result.Edges)
	}
	for _, routePath := range []string{"/orders", "/orders/:id", "/legacy"} {
		if !seenPaths[routePath] { t.Fatalf("expected nested or top-level route path %q, got %#v", routePath, seenPaths) }
	}
	if seenPaths["/fake"] || seenPaths["/commented"] {
		t.Fatalf("comment/string examples must not become router entries: %#v", seenPaths)
	}
}

func TestResolveFrontendRouteComponentsLeavesAliasPathsUnresolved(t *testing.T) {
	files := []SourceFile{
		{Path:"frontend/src/router/index.ts",Content:[]byte("const routes = [{ path: '/orders', component: () => import('@/views/Orders.vue') }];")},
		{Path:"frontend/src/views/Orders.vue",Content:[]byte("<template><div/></template>")},
	}
	result:=Analyze(files)
	for _,edge:=range result.Edges {
		if edge.RelationType=="ROUTES_TO_COMPONENT" && edge.Resolution!="UNRESOLVED" {
			t.Fatalf("unverified alias mapping must remain unresolved, got %#v",edge)
		}
	}
}

func TestResolveFrontendRouteComponentsMarksDuplicateModuleCandidatesAmbiguous(t *testing.T) {
	files := []SourceFile{
		{Path:"frontend/src/router/index.ts",Content:[]byte("const routes = [{ path: '/orders', component: () => import('../views/Orders') }];")},
		{Path:"frontend/src/views/Orders.vue",Content:[]byte("<template><div/></template>")},
		{Path:"frontend/src/views/Orders.ts",Content:[]byte("export default {}")},
	}
	result:=Analyze(files)
	for _,edge:=range result.Edges {
		if edge.RelationType=="ROUTES_TO_COMPONENT" {
			if edge.Resolution!="AMBIGUOUS" || edge.TargetKey!="" {
				t.Fatalf("duplicate module candidates must be ambiguous: %#v",edge)
			}
			return
		}
	}
	t.Fatal("expected route-to-component edge")
}
