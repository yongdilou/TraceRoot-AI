package codeindex

import (
	"go/ast"
	"go/token"
	"path"
	"regexp"
	"strconv"
	"strings"
)

var (
	fetchCallPattern     = regexp.MustCompile("\\bfetch\\s*\\(")
	requestCallPattern   = regexp.MustCompile("(?i)\\b(?:request|apiRequest)\\s*(?:<[^()\\n]*>)?\\s*\\(")
	apiClientCallPattern = regexp.MustCompile("(?i)\\b(?:axios|api|http|client|apiClient)\\s*\\.\\s*(get|post|put|patch|delete)\\s*\\(")
	fetchMethodPattern   = regexp.MustCompile("(?i)\\bmethod\\s*:\\s*['\"]\\s*(GET|POST|PUT|PATCH|DELETE)\\s*['\"]")
	templateExpression   = regexp.MustCompile("\\x24\\{[^}]*\\}")
	bracedRouteParameter = regexp.MustCompile("^\\{[^{}]+\\}$")
)

// extractFrontendAPICalls records calls whose URL is a literal string or template
// literal. URL variables and arbitrary request wrappers are intentionally omitted.
func extractFrontendAPICalls(filePath, content string, lineOffset int) []pendingEdge {
	fileKey := "file:" + filePath
	edges := make([]pendingEdge, 0)

	appendCall := func(method, rawURL string, offset int) {
		method = strings.ToUpper(strings.TrimSpace(method))
		if method != "GET" && method != "POST" && method != "PUT" &&
			method != "PATCH" && method != "DELETE" {
			return
		}
		endpoint := decodeJSString(rawURL)
		if !strings.HasPrefix(endpoint, "/") {
			return
		}
		edges = append(edges, pendingEdge{edge: Edge{
			SourceKey: fileKey,
			RelationType: "CALLS_API",
			TargetRef: method + " " + endpoint,
			Resolution: "UNRESOLVED",
			LineNumber: lineAt(content, offset) + lineOffset,
			Metadata: map[string]any{
				"http_method": method,
				"path_template": endpoint,
				"extraction": "literal_fetch_or_named_client",
			},
		}})
	}

	for _, match := range fetchCallPattern.FindAllStringIndex(content, -1) {
		openParen := match[1] - 1
		rawURL, urlEnd, ok := readJSString(content, match[1])
		if !ok {
			continue
		}
		method := "GET"
		callEnd := findJSCallEnd(content, openParen)
		if callEnd > urlEnd {
			if option := fetchMethodPattern.FindStringSubmatch(content[urlEnd:callEnd]); len(option) > 1 {
				method = strings.ToUpper(option[1])
			}
		}
		appendCall(method, rawURL, match[0])
	}

	for _, match := range requestCallPattern.FindAllStringIndex(content, -1) {
		openParen := match[1] - 1
		rawURL, urlEnd, ok := readJSString(content, match[1])
		if !ok {
			continue
		}
		method := "GET"
		callEnd := findJSCallEnd(content, openParen)
		if callEnd > urlEnd {
			if option := fetchMethodPattern.FindStringSubmatch(content[urlEnd:callEnd]); len(option) > 1 {
				method = strings.ToUpper(option[1])
			}
		}
		appendCall(method, rawURL, match[0])
	}

	for _, match := range apiClientCallPattern.FindAllStringSubmatchIndex(content, -1) {
		if len(match) < 4 {
			continue
		}
		method := strings.ToUpper(content[match[2]:match[3]])
		rawURL, _, ok := readJSString(content, match[1])
		if !ok {
			continue
		}
		appendCall(method, rawURL, match[0])
	}
	return edges
}

func readJSString(content string, start int) (string, int, bool) {
	for start < len(content) && (content[start] == ' ' || content[start] == '\t' ||
		content[start] == '\r' || content[start] == '\n') {
		start++
	}
	if start >= len(content) {
		return "", start, false
	}
	quote := content[start]
	if quote != '\'' && quote != '"' && quote != 96 {
		return "", start, false
	}
	for i := start + 1; i < len(content); i++ {
		if content[i] == '\\' {
			i++
			continue
		}
		if content[i] == quote {
			return content[start : i+1], i + 1, true
		}
	}
	return "", start, false
}

func decodeJSString(raw string) string {
	if len(raw) < 2 {
		return ""
	}
	value := raw[1 : len(raw)-1]
	value = strings.NewReplacer(
		"\\/", "/",
		"\\\\", "\\",
		"\\'", "'",
		"\\\"", "\"",
	).Replace(value)
	return templateExpression.ReplaceAllString(value, ":param")
}

func findJSCallEnd(content string, openParen int) int {
	if openParen < 0 || openParen >= len(content) || content[openParen] != '(' {
		return -1
	}
	depth := 0
	var quote byte
	for i := openParen; i < len(content); i++ {
		ch := content[i]
		if quote != 0 {
			if ch == '\\' {
				i++
				continue
			}
			if ch == quote {
				quote = 0
			}
			continue
		}
		if ch == '\'' || ch == '"' || ch == 96 {
			quote = ch
			continue
		}
		if ch == '/' && i+1 < len(content) {
			if content[i+1] == '/' {
				for i < len(content) && content[i] != '\n' {
					i++
				}
				continue
			}
			if content[i+1] == '*' {
				i += 2
				for i+1 < len(content) && !(content[i] == '*' && content[i+1] == '/') {
					i++
				}
				i++
				continue
			}
		}
		switch ch {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

type routeGroupState struct {
	prefix   string
	resolved bool
}

// staticRouteGroupPrefixes recognizes same-function Gin-style Group assignments.
// A dynamic or externally-defined prefix is recorded as unresolved.
func staticRouteGroupPrefixes(body *ast.BlockStmt, params *ast.FieldList) map[string]routeGroupState {
	states := make(map[string]routeGroupState)
	if params != nil {
		for _, field := range params.List {
			if !isKnownRootRouterType(field.Type) {
				continue
			}
			for _, name := range field.Names {
				states[name.Name] = routeGroupState{resolved: true}
			}
		}
	}
	if body == nil {
		return states
	}
	assignments := make([]*ast.AssignStmt, 0)
	ast.Inspect(body, func(node ast.Node) bool {
		if assignment, ok := node.(*ast.AssignStmt); ok {
			assignments = append(assignments, assignment)
		}
		return true
	})
	for pass := 0; pass <= len(assignments); pass++ {
		changed := false
		for _, assignment := range assignments {
			for i, lhs := range assignment.Lhs {
				name, ok := lhs.(*ast.Ident)
				if !ok || i >= len(assignment.Rhs) {
					continue
				}
				state, isGroup := routeGroupReceiverState(assignment.Rhs[i], states)
				if !isGroup {
					state, isGroup = staticGroupCallState(assignment.Rhs[i], states)
				}
				if !isGroup {
					state, isGroup = staticGinEngineConstructor(assignment.Rhs[i])
				}
				if !isGroup {
					continue
				}
				if previous, exists := states[name.Name]; !exists || previous != state {
					states[name.Name] = state
					changed = true
				}
			}
		}
		if !changed {
			break
		}
	}
	return states
}

func staticGroupCallState(expression ast.Expr, states map[string]routeGroupState) (routeGroupState, bool) {
	call, ok := expression.(*ast.CallExpr)
	if !ok {
		return routeGroupState{}, false
	}
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || selector.Sel.Name != "Group" {
		return routeGroupState{}, false
	}
	base, baseIsGroup := routeGroupReceiverState(selector.X, states)
	if !baseIsGroup || !base.resolved {
		return routeGroupState{resolved: false}, true
	}
	prefix := base.prefix
	if len(call.Args) == 0 {
		return routeGroupState{prefix: prefix, resolved: false}, true
	}
	literal, ok := call.Args[0].(*ast.BasicLit)
	if !ok || literal.Kind != token.STRING {
		return routeGroupState{prefix: prefix, resolved: false}, true
	}
	groupPath, err := strconv.Unquote(literal.Value)
	if err != nil {
		return routeGroupState{prefix: prefix, resolved: false}, true
	}
	return routeGroupState{prefix: joinRoutePath(prefix, groupPath), resolved: true}, true
}

func isKnownRootRouterType(expression ast.Expr) bool {
	name := strings.TrimPrefix(exprName(expression), "*")
	if strings.HasSuffix(name, "Group") {
		return false
	}
	return strings.HasSuffix(name, "Engine") || strings.HasSuffix(name, "Router")
}

func staticGinEngineConstructor(expression ast.Expr) (routeGroupState, bool) {
	call, ok := expression.(*ast.CallExpr)
	if !ok {
		return routeGroupState{}, false
	}
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || selector.Sel.Name != "Default" && selector.Sel.Name != "New" {
		return routeGroupState{}, false
	}
	packageName, ok := selector.X.(*ast.Ident)
	if !ok || packageName.Name != "gin" {
		return routeGroupState{}, false
	}
	return routeGroupState{resolved: true}, true
}

func routeGroupReceiverState(expression ast.Expr, states map[string]routeGroupState) (routeGroupState, bool) {
	switch value := expression.(type) {
	case *ast.Ident:
		state, ok := states[value.Name]
		return state, ok
	case *ast.CallExpr:
		if state, ok := staticGroupCallState(value, states); ok {
			return state, true
		}
		return staticGinEngineConstructor(value)
	default:
		return routeGroupState{}, false
	}
}

func routePathForReceiver(receiver ast.Expr, states map[string]routeGroupState, route string) (string, bool) {
	group, isKnownRouter := routeGroupReceiverState(receiver, states)
	if !isKnownRouter {
		return joinRoutePath("", route), false
	}
	return joinRoutePath(group.prefix, route), group.resolved
}

func joinRoutePath(prefix, suffix string) string {
	joined := strings.TrimRight(strings.TrimSpace(prefix), "/") + "/" + strings.TrimLeft(strings.TrimSpace(suffix), "/")
	cleaned := path.Clean(joined)
	if cleaned == "." || cleaned == "" {
		return "/"
	}
	if !strings.HasPrefix(cleaned, "/") {
		return "/" + cleaned
	}
	return cleaned
}

func normalizedRouteKey(targetRef string) (string, bool) {
	method, route, ok := strings.Cut(strings.TrimSpace(targetRef), " ")
	if !ok {
		return "", false
	}
	method = strings.ToUpper(strings.TrimSpace(method))
	if method != "GET" && method != "POST" && method != "PUT" &&
		method != "PATCH" && method != "DELETE" {
		return "", false
	}
	route = strings.TrimSpace(route)
	if index := strings.IndexAny(route, "?#"); index >= 0 {
		route = route[:index]
	}
	if !strings.HasPrefix(route, "/") {
		return "", false
	}
	route = templateExpression.ReplaceAllString(route, ":param")
	route = path.Clean(route)
	if route == "." {
		route = "/"
	}
	segments := strings.Split(strings.Trim(route, "/"), "/")
	normalized := make([]string, 0, len(segments))
	for _, segment := range segments {
		if segment == "" {
			continue
		}
		if strings.HasPrefix(segment, ":") || strings.HasPrefix(segment, "*") ||
			bracedRouteParameter.MatchString(segment) || strings.Contains(segment, ":param") {
			normalized = append(normalized, ":param")
			continue
		}
		normalized = append(normalized, segment)
	}
	return method + " /" + strings.Join(normalized, "/"), true
}

func resolveAPIRouteMatches(result *Result) {
	if result == nil {
		return
	}
	languageBySymbol := make(map[string]string, len(result.Symbols))
	for _, symbol := range result.Symbols {
		languageBySymbol[symbol.Key] = symbol.Language
	}
	routesByKey := make(map[string][]Edge)
	for _, edge := range result.Edges {
		if edge.RelationType != "DECLARES_ROUTE" || languageBySymbol[edge.SourceKey] != "GO" {
			continue
		}
		if resolved, exists := edge.Metadata["route_path_resolved"].(bool); exists && !resolved {
			continue
		}
		key, ok := normalizedRouteKey(edge.TargetRef)
		if !ok {
			continue
		}
		routesByKey[key] = append(routesByKey[key], edge)
	}
	apiEdges := append([]Edge(nil), result.Edges...)
	for _, apiCall := range apiEdges {
		if apiCall.RelationType != "CALLS_API" {
			continue
		}
		key, ok := normalizedRouteKey(apiCall.TargetRef)
		if !ok {
			continue
		}
		matches := routesByKey[key]
		switch len(matches) {
		case 0:
			// The absence of a match is retained as an API call, not guessed.
		case 1:
			route := matches[0]
			result.Edges = append(result.Edges, Edge{
				SourceKey: apiCall.SourceKey,
				TargetKey: route.SourceKey,
				RelationType: "MATCHES_ROUTE",
				TargetRef: route.TargetRef,
				Resolution: "RESOLVED",
				LineNumber: apiCall.LineNumber,
				Metadata: map[string]any{
					"match_basis": "http_method_and_normalized_path",
					"backend_route_line": route.LineNumber,
					"backend_route_symbol": route.SourceKey,
				},
			})
		default:
			result.Edges = append(result.Edges, Edge{
				SourceKey: apiCall.SourceKey,
				RelationType: "MATCHES_ROUTE",
				TargetRef: apiCall.TargetRef,
				Resolution: "AMBIGUOUS",
				LineNumber: apiCall.LineNumber,
				Metadata: map[string]any{
					"match_basis": "http_method_and_normalized_path",
					"candidate_route_count": len(matches),
				},
			})
		}
	}
}
