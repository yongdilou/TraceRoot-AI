package codeindex

import (
	"strings"
	"testing"
)

func TestAnalyzeBuildsVueComponentAPICallToGoRouteGraph(t *testing.T) {
	files := []SourceFile{
		{
			Path: "frontend/src/router/index.ts",
			Content: []byte("const routes = [{ path: '/orders', component: () => import('../views/Orders.vue') }];\n"),
		},
		{
			Path: "frontend/src/views/Orders.vue",
			Content: []byte(
				"<template><div>orders</div></template>\n" +
					"<script setup lang=\"ts\">\n" +
					"const list = () => fetch('/api/orders');\n" +
					"const detail = () => api.get('/api/orders/detail');\n" +
					"</script>\n",
			),
		},
		{
			Path: "backend/routes.go",
			Content: []byte(
				"package backend\n" +
					"type Router struct{}\n" +
					"type RouterGroup struct{}\n" +
					"func (Router) Group(string) RouterGroup { return RouterGroup{} }\n" +
					"func (RouterGroup) GET(string, func()) {}\n" +
					"func ListOrders() {}\n" +
					"func GetOrderDetail() {}\n" +
					"func Register(r Router) {\n" +
					"  api := r.Group(\"/api\")\n" +
					"  api.GET(\"/orders\", ListOrders)\n" +
					"  api.GET(\"/orders/detail\", GetOrderDetail)\n" +
					"}\n",
			),
		},
	}
	result := AnalyzeWithModule(files, "example.com/traceroot")

	componentKey := "vue:frontend/src/views/Orders.vue:COMPONENT:Orders"
	symbols := map[string]Symbol{}
	for _, symbol := range result.Symbols {
		symbols[symbol.Key] = symbol
	}
	if symbols[componentKey].Kind != "COMPONENT" {
		t.Fatalf("Vue component symbol missing: %#v", symbols[componentKey])
	}

	var routeLinks, functionLinks, ownershipLinks, apiCalls, routeMatches int
	callKeys := map[string]bool{}
	for _, edge := range result.Edges {
		switch edge.RelationType {
		case "ROUTES_TO_COMPONENT":
			if edge.Resolution != "RESOLVED" || edge.TargetKey != componentKey {
				t.Fatalf("router must link to the exact Vue component: %#v", edge)
			}
			routeLinks++
		case "DECLARES_FUNCTION":
			if edge.SourceKey != componentKey || edge.TargetKey == "" || edge.Resolution != "RESOLVED" {
				t.Fatalf("component function declaration edge is invalid: %#v", edge)
			}
			if symbols[edge.TargetKey].Kind != "FUNCTION" {
				t.Fatalf("component declaration target must be FUNCTION: %#v", symbols[edge.TargetKey])
			}
			functionLinks++
		case "DECLARES_API_CALL":
			owner := symbols[edge.SourceKey]
			if owner.Kind != "FUNCTION" || owner.FilePath != "frontend/src/views/Orders.vue" || edge.TargetKey == "" || edge.Resolution != "RESOLVED" {
				t.Fatalf("API call must be owned by the recognized Vue function scope: %#v (owner=%#v)", edge, owner)
			}
			if symbols[edge.TargetKey].Kind != "API_CALL" {
				t.Fatalf("function ownership target must be API_CALL: %#v", symbols[edge.TargetKey])
			}
			callKeys[edge.TargetKey] = true
			ownershipLinks++
		case "CALLS_API":
			if symbols[edge.SourceKey].Kind != "API_CALL" {
				t.Fatalf("CALLS_API must originate at a call-site symbol: %#v", edge)
			}
			apiCalls++
		case "MATCHES_ROUTE":
			if symbols[edge.SourceKey].Kind != "API_CALL" || edge.TargetKey == "" || edge.Resolution != "RESOLVED" {
				t.Fatalf("route match must be anchored to one API call-site: %#v", edge)
			}
			if !strings.Contains(edge.TargetKey, "backend/routes.go") {
				t.Fatalf("route match must point to Go route registration: %#v", edge)
			}
			routeMatches++
		}
	}
	if routeLinks != 1 || functionLinks != 2 || ownershipLinks != 2 || apiCalls != 2 || routeMatches != 2 {
		t.Fatalf("unexpected frontend-to-backend graph counts: routeLinks=%d functions=%d ownership=%d calls=%d matches=%d edges=%#v",
			routeLinks, functionLinks, ownershipLinks, apiCalls, routeMatches, result.Edges)
	}
	if len(callKeys) != 2 {
		t.Fatalf("multiple call sites in one component must have unique symbols: %#v", callKeys)
	}

	for _, symbol := range result.Symbols {
		if symbol.Kind != "API_CALL" {
			continue
		}
		if symbol.LineStart < 3 || symbol.LineStart > 4 {
			t.Fatalf("API_CALL line must point into the Vue script block: %#v", symbol)
		}
		if _, ok := symbol.Metadata["http_method"].(string); !ok {
			t.Fatalf("API_CALL should expose its HTTP method: %#v", symbol)
		}
		if _, ok := symbol.Metadata["path_template"].(string); !ok {
			t.Fatalf("API_CALL should expose its normalized path: %#v", symbol)
		}
	}
}

func TestAnalyzeLeavesUnmatchedAndAmbiguousAPIEndpointsExplicit(t *testing.T) {
	files := []SourceFile{
		{
			Path: "frontend/src/views/Orders.vue",
			Content: []byte(
				"<script setup>\n" +
					"fetch('/api/not-registered');\n" +
					"fetch('/api/duplicate');\n" +
					"</script>\n",
			),
		},
		{
			Path: "backend/a.go",
			Content: []byte(
				"package backend\n" +
					"type Router struct{}\n" +
					"func (Router) GET(string, func()) {}\n" +
					"func First() {}\n" +
					"func RegisterA(r Router) { r.GET(\"/api/duplicate\", First) }\n",
			),
		},
		{
			Path: "backend/b.go",
			Content: []byte(
				"package backend\n" +
					"type Router struct{}\n" +
					"func (Router) GET(string, func()) {}\n" +
					"func Second() {}\n" +
					"func RegisterB(r Router) { r.GET(\"/api/duplicate\", Second) }\n",
			),
		},
	}
	result := Analyze(files)
	var unresolved, ambiguous int
	for _, edge := range result.Edges {
		if edge.RelationType != "MATCHES_ROUTE" {
			continue
		}
		switch edge.Resolution {
		case "UNRESOLVED":
			unresolved++
		case "AMBIGUOUS":
			ambiguous++
			if edge.TargetKey != "" {
				t.Fatalf("ambiguous edge must not select a candidate: %#v", edge)
			}
		}
	}
	if unresolved != 1 || ambiguous != 1 {
		t.Fatalf("unmatched and duplicate endpoints must remain explicit: unresolved=%d ambiguous=%d edges=%#v",
			unresolved, ambiguous, result.Edges)
	}
}
