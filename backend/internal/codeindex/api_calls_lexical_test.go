package codeindex

import "testing"

func TestExtractFrontendAPICallsIgnoresCommentsAndQuotedExamples(t *testing.T) {
	tick := string(byte(96))
	content := "// fetch('/line-comment')\n" +
		"const note = \"fetch('/string-literal')\";\n" +
		"/* api.get('/block-comment') */\n" +
		"const example = " + tick + "axios.post('/template-string-example')" + tick + ";\n" +
		"fetch(" + tick + "/api/orders/" + string(byte(36)) + "{id}" + tick + ");\n" +
		"api.get('/orders');\n" +
		"request('/custom', { method: 'DELETE' });\n"

	edges := extractFrontendAPICalls("src/api.ts", content, 0)
	if len(edges) != 3 {
		t.Fatalf("expected only three executable API calls, got %d: %#v", len(edges), edges)
	}

	got := map[string]int{}
	for _, item := range edges {
		got[item.edge.TargetRef]++
	}
	for _, target := range []string{
		"GET /api/orders/:param",
		"GET /orders",
		"DELETE /custom",
	} {
		if got[target] != 1 {
			t.Fatalf("expected exactly one %q edge, got %#v", target, got)
		}
	}
}

func TestExtractFrontendAPICallsAllowsCommentsBetweenCallTokens(t *testing.T) {
	content := "fetch /* comment */ ( /* url follows */ '/api/orders');\n" +
		"api /* client */ . /* method */ post /* call */ ('/api/orders');\n" +
		"request /* type follows */ <OrderResponse> ('/api/orders');\n"

	edges := extractFrontendAPICalls("src/api.ts", content, 0)
	if len(edges) != 3 {
		t.Fatalf("expected three calls with inter-token comments, got %d: %#v", len(edges), edges)
	}
}
