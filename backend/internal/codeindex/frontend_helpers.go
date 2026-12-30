package codeindex

import (
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var (
	namedFrontendImportPattern = regexp.MustCompile("(?m)^[ \\t]*import[ \\t]*\\{([^}\\n]+)\\}[ \\t]*from[ \\t]*(['\\\"])([^'\\\"]+)['\\\"][ \\t]*;?[ \\t]*$")
	namedFrontendBindingPattern = regexp.MustCompile("^(?:type[ \\t]+)?([A-Za-z_$][A-Za-z0-9_$]*)(?:[ \\t]+as[ \\t]+([A-Za-z_$][A-Za-z0-9_$]*))?$")
	exportedFrontendFunctionPattern = regexp.MustCompile("(?m)^[ \\t]*export[ \\t]+(?:async[ \\t]+)?function[ \\t]+([A-Za-z_$][A-Za-z0-9_$]*)[ \\t]*\\(")
	exportedFrontendArrowPattern = regexp.MustCompile("(?m)^[ \\t]*export[ \\t]+(?:const|let|var)[ \\t]+([A-Za-z_$][A-Za-z0-9_$]*)[ \\t]*=")
)

// resolveFrontendFunctionCalls links a Vue component to named helper exports only
// when the import is relative, the target module is unique, the export is explicit,
// and a real call expression is present outside comments and quoted strings.
func resolveFrontendFunctionCalls(result *Result, files []SourceFile) {
	sourceByPath := make(map[string]SourceFile, len(files))
	for _, source := range files {
		sourceByPath[path.Clean(source.Path)] = source
	}

	for _, component := range result.Symbols {
		if component.Kind != "COMPONENT" || component.Language != "VUE" {
			continue
		}
		source, ok := sourceByPath[path.Clean(component.FilePath)]
		if !ok {
			continue
		}
		script, lineOffset, ok := extractVueScript(string(source.Content))
		if !ok {
			continue
		}
		for _, match := range namedFrontendImportPattern.FindAllStringSubmatch(script, -1) {
			specifier := match[3]
			targetPath := ""
			if strings.HasPrefix(specifier, ".") {
				targetPath = path.Clean(path.Join(path.Dir(component.FilePath), specifier))
			}
			for _, binding := range strings.Split(match[1], ",") {
				binding = strings.TrimSpace(binding)
				// Type-only imports do not create runtime bindings and therefore
				// cannot establish a component-to-function call edge.
				if strings.HasPrefix(binding, "type ") || strings.HasPrefix(binding, "type\t") {
					continue
				}
				parts := namedFrontendBindingPattern.FindStringSubmatch(binding)
				if len(parts) == 0 {
					continue
				}
				exportName, localName := parts[1], parts[1]
				if parts[2] != "" {
					localName = parts[2]
				}
				offsets := frontendIdentifierCalls(script, localName)
				for _, offset := range offsets {
					line := lineAt(script, offset) + lineOffset
					edge := Edge{
						SourceKey: component.Key,
						RelationType: "CALLS_FRONTEND_FUNCTION",
						TargetRef: specifier + "#" + exportName,
						Resolution: "UNRESOLVED",
						LineNumber: line,
						Metadata: map[string]any{
							"import_specifier": specifier,
							"export_name": exportName,
							"local_name": localName,
							"resolution_basis": "relative_named_import_and_callsite",
						},
					}
					var candidates []SourceFile
					if targetPath != "" {
						candidates = frontendModuleCandidates(targetPath, sourceByPath)
					}
					switch len(candidates) {
					case 0:
						// Keep the unresolved edge: an absent or unsupported module is
						// missing evidence, not permission to guess an alias.
					case 1:
						exports := exportedFrontendFunctions(candidates[0], exportName, result.Symbols)
						switch len(exports) {
						case 1:
							edge.TargetKey = exports[0].Key
							edge.Resolution = "RESOLVED"
						case 0:
							// An unexported or unsupported declaration is not callable
							// through this named import with proven semantics.
						default:
							edge.Resolution = "AMBIGUOUS"
						}
					default:
						edge.Resolution = "AMBIGUOUS"
					}
					result.Edges = append(result.Edges, edge)
				}
			}
		}
	}
}

func frontendModuleCandidates(base string, sources map[string]SourceFile) []SourceFile {
	candidates := make([]SourceFile, 0, 1)
	seen := make(map[string]bool)
	add := func(candidate string) {
		candidate = path.Clean(candidate)
		if seen[candidate] {
			return
		}
		if source, ok := sources[candidate]; ok {
			seen[candidate] = true
			candidates = append(candidates, source)
		}
	}
	if path.Ext(base) != "" {
		add(base)
		return candidates
	}
	for _, extension := range []string{".ts", ".tsx", ".js", ".jsx"} {
		add(base + extension)
	}
	for _, name := range []string{"index.ts", "index.tsx", "index.js", "index.jsx"} {
		add(path.Join(base, name))
	}
	return candidates
}

func exportedFrontendFunctions(source SourceFile, name string, symbols []Symbol) []Symbol {
	contents := string(source.Content)
	explicitlyExported := false
	for _, match := range exportedFrontendFunctionPattern.FindAllStringSubmatchIndex(contents, -1) {
		if frontendCodeOffset(contents, match[0]) && contents[match[2]:match[3]] == name {
			explicitlyExported = true
			break
		}
	}
	if !explicitlyExported {
		for _, match := range exportedFrontendArrowPattern.FindAllStringSubmatchIndex(contents, -1) {
			if frontendCodeOffset(contents, match[0]) && contents[match[2]:match[3]] == name {
				explicitlyExported = true
				break
			}
		}
	}
	if !explicitlyExported {
		return nil
	}
	matches := make([]Symbol, 0, 1)
	for _, symbol := range symbols {
		if symbol.FilePath == source.Path && symbol.Kind == "FUNCTION" && symbol.Name == name {
			matches = append(matches, symbol)
		}
	}
	return matches
}

func frontendIdentifierCalls(content, name string) []int {
	offsets := make([]int, 0)
	for i := 0; i < len(content); {
		switch {
		case strings.HasPrefix(content[i:], "//"):
			i = skipJSLineComment(content, i)
		case strings.HasPrefix(content[i:], "/*"):
			i = skipJSBlockComment(content, i)
		case content[i] == '\'' || content[i] == '"' || content[i] == 96:
			i = skipJSQuoted(content, i)
		case isJSIdentifierStart(content[i]):
			start := i
			i = skipJSIdentifier(content, i)
			if content[start:i] != name {
				continue
			}
			previous := start - 1
			for previous >= 0 && (content[previous] == ' ' || content[previous] == '\t' || content[previous] == '\r' || content[previous] == '\n') {
				previous--
			}
			if previous >= 0 && (content[previous] == '.' || content[previous] == '@') {
				continue
			}
			next := skipJSWhitespaceAndComments(content, i)
			if next < len(content) && content[next] == '(' {
				offsets = append(offsets, start)
			}
		default:
			i++
		}
	}
	return offsets
}

func frontendCodeOffset(content string, target int) bool {
	for i := 0; i < len(content); {
		if i == target {
			return true
		}
		switch {
		case strings.HasPrefix(content[i:], "//"):
			i = skipJSLineComment(content, i)
		case strings.HasPrefix(content[i:], "/*"):
			i = skipJSBlockComment(content, i)
		case content[i] == '\'' || content[i] == '"' || content[i] == 96:
			i = skipJSQuoted(content, i)
		default:
			i++
		}
	}
	return target == len(content)
}

type frontendFunctionScope struct {
	key string
	name string
	declarationOffset int
	nameOffset int
	boundaryOffset int
	bodyStart int
	bodyEnd int
	bodyMode string
	line int
}

func resolveFrontendAPICallOwners(filePath, content, language string, lineOffset int, ownerKey string, symbols, apiSymbols []Symbol, apiEdges []pendingEdge) []pendingEdge {
	scopes := frontendFunctionScopes(filePath, content, language, lineOffset, symbols)
	if len(scopes) == 0 { return nil }
	recognizedBoundaries := make(map[int]bool, len(scopes))
	for _, scope := range scopes { recognizedBoundaries[scope.boundaryOffset] = true }

	functionEdges := make([]pendingEdge, 0, len(scopes))
	seenFunctionEdges := make(map[string]bool)
	for _, scope := range scopes {
		if seenFunctionEdges[scope.key] { continue }
		seenFunctionEdges[scope.key] = true
		functionEdges = append(functionEdges, pendingEdge{edge: Edge{
			SourceKey: ownerKey, TargetKey: scope.key, RelationType: "DECLARES_FUNCTION",
			TargetRef: scope.name, Resolution: "RESOLVED", LineNumber: scope.line,
			Metadata: map[string]any{
				"body_mode": scope.bodyMode,
				"scope_start_line": lineAt(content, scope.bodyStart)+lineOffset,
				"scope_end_line": lineAt(content, scope.bodyEnd)+lineOffset,
				"scope_basis": "named_function_lexical_body",
			},
		}})
	}

	for _, apiSymbol := range apiSymbols {
		if apiSymbol.Kind != "API_CALL" { continue }
		offset, ok := apiSymbol.Metadata["call_offset"].(int)
		if !ok { continue }
		best, ok := frontendInnermostFunctionScope(content, scopes, offset, recognizedBoundaries)
		if !ok { continue }
		for i := range apiEdges {
			if apiEdges[i].edge.RelationType == "DECLARES_API_CALL" && apiEdges[i].edge.TargetKey == apiSymbol.Key {
				apiEdges[i].edge.SourceKey = best.key
				apiEdges[i].edge.Metadata = cloneEdgeMetadata(apiEdges[i].edge.Metadata)
				apiEdges[i].edge.Metadata["owner_scope"] = "FUNCTION"
				apiEdges[i].edge.Metadata["owner_symbol"] = best.key
				break
			}
		}
	}
	return functionEdges
}

func cloneEdgeMetadata(metadata map[string]any) map[string]any {
	clone := make(map[string]any, len(metadata)+2)
	for key, value := range metadata { clone[key] = value }
	return clone
}

func frontendFunctionScopes(filePath, content, language string, lineOffset int, symbols []Symbol) []frontendFunctionScope {
	symbolCounts := make(map[string]int)
	for _, symbol := range symbols {
		if symbol.Kind == "FUNCTION" && symbol.FilePath == filePath { symbolCounts[symbol.Key]++ }
	}
	scopes := make([]frontendFunctionScope, 0)
	appendScope := func(name string, declarationOffset, nameOffset, boundaryOffset, bodyStart, bodyEnd int, bodyMode string) {
		// Keep zero-width bodies as callable declarations (for example, `function noop() {}`).
		// They can be valid call targets, but the half-open body range still prevents
		// them from being selected as callers by frontendInnermostFunctionScope.
		if bodyStart < 0 || bodyEnd < bodyStart || boundaryOffset < 0 { return }
		line := lineAt(content, declarationOffset)+lineOffset
		key := strings.ToLower(language)+":"+filePath+":FUNCTION:"+name+":"+strconv.Itoa(line)
		if symbolCounts[key] != 1 { return }
		scopes = append(scopes, frontendFunctionScope{
			key:key, name:name, declarationOffset:declarationOffset, nameOffset:nameOffset, boundaryOffset:boundaryOffset,
			bodyStart:bodyStart, bodyEnd:bodyEnd, bodyMode:bodyMode, line:line,
		})
	}

	for _, match := range tsFunctionPattern.FindAllStringSubmatchIndex(content, -1) {
		if !frontendCodeOffset(content, match[0]) { continue }
		name := content[match[2]:match[3]]
		openParen := match[1]-1
		if openParen < 0 || openParen >= len(content) || content[openParen] != '(' { continue }
		closeParen := frontendMatchingDelimiter(content, openParen, '(', ')')
		if closeParen < 0 { continue }
		bodyOpen := frontendFunctionBodyOpen(content, closeParen+1)
		if bodyOpen < 0 { continue }
		bodyClose := frontendMatchingDelimiter(content, bodyOpen, '{', '}')
		if bodyClose < 0 { continue }
		keywordOffset := strings.Index(content[match[0]:match[1]], "function")
		if keywordOffset < 0 { continue }
		appendScope(name, match[0], match[2], match[0]+keywordOffset, bodyOpen+1, bodyClose, "BLOCK")
	}

	for _, match := range tsArrowPattern.FindAllStringSubmatchIndex(content, -1) {
		if !frontendCodeOffset(content, match[0]) { continue }
		name := content[match[2]:match[3]]
		relativeArrow := strings.LastIndex(content[match[0]:match[1]], "=>")
		if relativeArrow < 0 { continue }
		arrowOffset := match[0]+relativeArrow
		bodyStart := skipJSWhitespaceAndComments(content, arrowOffset+2)
		if bodyStart >= len(content) { continue }
		if content[bodyStart] == '{' {
			bodyClose := frontendMatchingDelimiter(content, bodyStart, '{', '}')
			if bodyClose >= 0 { appendScope(name, match[0], match[2], arrowOffset, bodyStart+1, bodyClose, "BLOCK") }
			continue
		}
		bodyEnd := frontendArrowExpressionEnd(content, bodyStart)
		if bodyEnd > bodyStart { appendScope(name, match[0], match[2], arrowOffset, bodyStart, bodyEnd, "EXPRESSION") }
	}
	// A recognized named function declared inside an unsupported anonymous
	// callback is not a safe lexical caller: its body is nested in a callable
	// whose invocation and ownership are not modeled. Filter such scopes while
	// retaining named scopes declared after the callback has closed.
	recognizedBoundaries := make(map[int]bool, len(scopes))
	for _, scope := range scopes {
		recognizedBoundaries[scope.boundaryOffset] = true
	}
	filteredScopes := scopes[:0]
	for _, scope := range scopes {
		if frontendScopeInsideUnmodeledCallable(content, scope.declarationOffset, recognizedBoundaries) {
			continue
		}
		filteredScopes = append(filteredScopes, scope)
	}
	return filteredScopes
}

func frontendMatchingDelimiter(content string, open int, opening, closing byte) int {
	if open < 0 || open >= len(content) || content[open] != opening { return -1 }
	depth := 0
	for i := open; i < len(content); {
		switch {
		case strings.HasPrefix(content[i:], "//"): i = skipJSLineComment(content, i)
		case strings.HasPrefix(content[i:], "/*"): i = skipJSBlockComment(content, i)
		case content[i] == '\'' || content[i] == '"' || content[i] == 96: i = skipJSQuoted(content, i)
		case content[i] == opening: depth++; i++
		case content[i] == closing:
			depth--
			if depth == 0 { return i }
			i++
		default: i++
		}
	}
	return -1
}

func frontendFunctionBodyOpen(content string, start int) int {
	cursor := skipJSWhitespaceAndComments(content, start)
	if cursor >= len(content) { return -1 }
	if content[cursor] == '{' { return cursor }
	if content[cursor] != ':' { return -1 }
	cursor = skipJSWhitespaceAndComments(content, cursor+1)
	typeStart := cursor
	angleDepth, parenDepth, bracketDepth := 0, 0, 0
	for cursor < len(content) {
		switch {
		case strings.HasPrefix(content[cursor:], "//"): cursor = skipJSLineComment(content, cursor)
		case strings.HasPrefix(content[cursor:], "/*"): cursor = skipJSBlockComment(content, cursor)
		case content[cursor] == '\'' || content[cursor] == '"' || content[cursor] == 96: cursor = skipJSQuoted(content, cursor)
		case strings.HasPrefix(content[cursor:], "=>") || content[cursor] == ';': return -1
		case content[cursor] == '{':
			if cursor == typeStart || angleDepth > 0 || parenDepth > 0 || bracketDepth > 0 { return -1 }
			return cursor
		case content[cursor] == '<': angleDepth++; cursor++
		case content[cursor] == '>':
			if angleDepth > 0 { angleDepth-- }
			cursor++
		case content[cursor] == '(': parenDepth++; cursor++
		case content[cursor] == ')':
			if parenDepth > 0 { parenDepth-- }
			cursor++
		case content[cursor] == '[': bracketDepth++; cursor++
		case content[cursor] == ']':
			if bracketDepth > 0 { bracketDepth-- }
			cursor++
		default: cursor++
		}
	}
	return -1
}

func frontendArrowExpressionEnd(content string, start int) int {
	parenDepth, bracketDepth, braceDepth := 0, 0, 0
	for i := start; i < len(content); {
		switch {
		case strings.HasPrefix(content[i:], "//"): i = skipJSLineComment(content, i)
		case strings.HasPrefix(content[i:], "/*"): i = skipJSBlockComment(content, i)
		case content[i] == '\'' || content[i] == '"' || content[i] == 96: i = skipJSQuoted(content, i)
		case content[i] == '(': parenDepth++; i++
		case content[i] == ')':
			if parenDepth == 0 && bracketDepth == 0 && braceDepth == 0 { return i }
			if parenDepth > 0 { parenDepth-- }
			i++
		case content[i] == '[': bracketDepth++; i++
		case content[i] == ']':
			if bracketDepth == 0 && parenDepth == 0 && braceDepth == 0 { return i }
			if bracketDepth > 0 { bracketDepth-- }
			i++
		case content[i] == '{': braceDepth++; i++
		case content[i] == '}':
			if braceDepth == 0 && parenDepth == 0 && bracketDepth == 0 { return i }
			if braceDepth > 0 { braceDepth-- }
			i++
		case (content[i] == ';' || content[i] == ',' || content[i] == '\n' || content[i] == '\r') && parenDepth == 0 && bracketDepth == 0 && braceDepth == 0:
			return i
		default: i++
		}
	}
	return len(content)
}

func frontendScopeInsideUnmodeledCallable(content string, declarationOffset int, recognized map[int]bool) bool {
	if declarationOffset < 0 || declarationOffset > len(content) {
		return true
	}
	for i := 0; i < declarationOffset; {
		switch {
		case strings.HasPrefix(content[i:], "//"):
			i = skipJSLineComment(content, i)
		case strings.HasPrefix(content[i:], "/*"):
			i = skipJSBlockComment(content, i)
		case content[i] == '\'' || content[i] == '"' || content[i] == 96:
			i = skipJSQuoted(content, i)
		case strings.HasPrefix(content[i:], "=>"):
			if !recognized[i] {
				bodyStart := skipJSWhitespaceAndComments(content, i+2)
				if bodyStart < declarationOffset && bodyStart < len(content) {
					bodyEnd := -1
					if content[bodyStart] == '{' {
						bodyEnd = frontendMatchingDelimiter(content, bodyStart, '{', '}')
					} else {
						bodyEnd = frontendArrowExpressionEnd(content, bodyStart)
					}
					if bodyEnd < 0 {
						return true
					}
					if declarationOffset > bodyStart && declarationOffset < bodyEnd {
						return true
					}
				}
			}
			i += 2
		case isJSIdentifierStart(content[i]):
			start := i
			i = skipJSIdentifier(content, i)
			if content[start:i] != "function" || recognized[start] {
				continue
			}
			cursor := skipJSWhitespaceAndComments(content, i)
			if cursor < len(content) && content[cursor] == '*' {
				cursor++
				cursor = skipJSWhitespaceAndComments(content, cursor)
			}
			if cursor < len(content) && isJSIdentifierStart(content[cursor]) {
				cursor = skipJSIdentifier(content, cursor)
				cursor = skipJSWhitespaceAndComments(content, cursor)
			}
			if cursor >= len(content) || content[cursor] != '(' {
				continue
			}
			paramsEnd := frontendMatchingDelimiter(content, cursor, '(', ')')
			if paramsEnd < 0 {
				return true
			}
			bodyStart := frontendFunctionBodyOpen(content, paramsEnd+1)
			if bodyStart < 0 {
				continue
			}
			bodyEnd := frontendMatchingDelimiter(content, bodyStart, '{', '}')
			if bodyEnd < 0 {
				return true
			}
			if declarationOffset > bodyStart && declarationOffset < bodyEnd {
				return true
			}
		default:
			i++
		}
	}
	return false
}

func frontendHasUnmodeledNestedCallable(content string, start, end int, recognized map[int]bool) bool {
	if start < 0 || end > len(content) || start > end { return true }
	for i := start; i < end; {
		switch {
		case strings.HasPrefix(content[i:], "//"): i = skipJSLineComment(content, i)
		case strings.HasPrefix(content[i:], "/*"): i = skipJSBlockComment(content, i)
		case content[i] == '\'' || content[i] == '"' || content[i] == 96: i = skipJSQuoted(content, i)
		case strings.HasPrefix(content[i:], "=>"):
			if !recognized[i] { return true }
			i += 2
		case isJSIdentifierStart(content[i]):
			startIdent := i
			i = skipJSIdentifier(content, i)
			if content[startIdent:i] == "function" && !recognized[startIdent] { return true }
		default: i++
		}
	}
	return false
}


// resolveFrontendLocalFunctionCalls adds same-file direct call edges between named
// frontend functions. It does not resolve imports, re-exports, properties or dynamic
// dispatch. Duplicate function names remain AMBIGUOUS and unmodeled callbacks remain
// outside a confirmed caller scope.
func resolveFrontendLocalFunctionCalls(filePath, content, language string, lineOffset int, symbols []Symbol) []pendingEdge {
	scopes := frontendFunctionScopes(filePath, content, language, lineOffset, symbols)
	if len(scopes) == 0 {
		return nil
	}

	byName := make(map[string][]frontendFunctionScope)
	declarationOffsets := make(map[int]bool, len(scopes))
	recognizedBoundaries := make(map[int]bool, len(scopes))
	for _, scope := range scopes {
		byName[scope.name] = append(byName[scope.name], scope)
		declarationOffsets[scope.nameOffset] = true
		recognizedBoundaries[scope.boundaryOffset] = true
	}

	names := make([]string, 0, len(byName))
	for name := range byName {
		names = append(names, name)
	}
	sort.Strings(names)

	edges := make([]pendingEdge, 0)
	for _, targetName := range names {
		candidates := byName[targetName]
		for _, offset := range frontendIdentifierCalls(content, targetName) {
			if declarationOffsets[offset] {
				continue
			}
			caller, ok := frontendInnermostFunctionScope(content, scopes, offset, recognizedBoundaries)
			if !ok {
				continue
			}

			edge := Edge{
				SourceKey: caller.key,
				RelationType: "CALLS_FRONTEND_FUNCTION",
				TargetRef: targetName,
				Resolution: "UNRESOLVED",
				LineNumber: lineAt(content, offset) + lineOffset,
				Metadata: map[string]any{
					"call_name": targetName,
					"candidate_count": len(candidates),
					"resolution_basis": "same_file_named_function_callsite",
				},
			}
			switch len(candidates) {
			case 1:
				edge.TargetKey = candidates[0].key
				edge.Resolution = "RESOLVED"
			default:
				edge.Resolution = "AMBIGUOUS"
			}
			edges = append(edges, pendingEdge{edge: edge})
		}
	}
	return edges
}

func frontendInnermostFunctionScope(content string, scopes []frontendFunctionScope, offset int, recognized map[int]bool) (frontendFunctionScope, bool) {
	bestSpan := len(content) + 1
	var best []frontendFunctionScope
	for _, scope := range scopes {
		if offset < scope.bodyStart || offset >= scope.bodyEnd {
			continue
		}
		if frontendHasUnmodeledNestedCallable(content, scope.bodyStart, offset, recognized) {
			continue
		}
		span := scope.bodyEnd - scope.bodyStart
		if span < bestSpan {
			bestSpan = span
			best = []frontendFunctionScope{scope}
		} else if span == bestSpan {
			best = append(best, scope)
		}
	}
	if len(best) != 1 {
		return frontendFunctionScope{}, false
	}
	return best[0], true
}


// resolveFrontendImportedFunctionCalls links callsites inside named frontend
// functions to explicitly exported named imports from one unique relative module.
// It intentionally does not infer re-exports, aliases or dynamic dispatch.
func resolveFrontendImportedFunctionCalls(result *Result, files []SourceFile) {
	sourceByPath := make(map[string]SourceFile, len(files))
	for _, source := range files {
		sourceByPath[path.Clean(source.Path)] = source
	}

	for _, source := range files {
		language := languageForPath(source.Path)
		switch language {
		case "TS", "TSX", "JS", "JSX":
		default:
			continue
		}

		content := string(source.Content)
		scopes := frontendFunctionScopes(source.Path, content, language, 0, result.Symbols)
		if len(scopes) == 0 {
			continue
		}
		recognizedBoundaries := make(map[int]bool, len(scopes))
		for _, scope := range scopes {
			recognizedBoundaries[scope.boundaryOffset] = true
		}

		for _, match := range namedFrontendImportPattern.FindAllStringSubmatch(content, -1) {
			specifier := match[3]
			targetPath := ""
			if strings.HasPrefix(specifier, ".") {
				targetPath = path.Clean(path.Join(path.Dir(source.Path), specifier))
			}

			for _, binding := range strings.Split(match[1], ",") {
				binding = strings.TrimSpace(binding)
				// Inline type imports do not establish runtime bindings.
				if strings.HasPrefix(binding, "type ") || strings.HasPrefix(binding, "type\t") {
					continue
				}
				parts := namedFrontendBindingPattern.FindStringSubmatch(binding)
				if len(parts) == 0 {
					continue
				}
				exportName, localName := parts[1], parts[1]
				if parts[2] != "" {
					localName = parts[2]
				}
				// A recognized local declaration or parameter with the same name
				// may shadow the imported binding. Keep those callsites unlinked.
				if frontendImportedBindingShadowed(content, localName, scopes) {
					continue
				}

				candidates := []SourceFile(nil)
				if targetPath != "" {
					candidates = frontendModuleCandidates(targetPath, sourceByPath)
				}
				for _, offset := range frontendIdentifierCalls(content, localName) {
					caller, ok := frontendInnermostFunctionScope(content, scopes, offset, recognizedBoundaries)
					if !ok {
						// Top-level calls and calls in unsupported callback bodies
						// have no proven named function owner.
						continue
					}

					edge := Edge{
						SourceKey: caller.key,
						RelationType: "CALLS_FRONTEND_FUNCTION",
						TargetRef: specifier + "#" + exportName,
						Resolution: "UNRESOLVED",
						LineNumber: lineAt(content, offset),
						Metadata: map[string]any{
							"import_specifier": specifier,
							"export_name": exportName,
							"local_name": localName,
							"call_name": localName,
							"caller_symbol": caller.key,
							"caller_scope": "FUNCTION",
							"module_candidate_count": len(candidates),
							"resolution_basis": "relative_named_import_function_callsite",
						},
					}
					switch len(candidates) {
					case 0:
						// Missing modules and unsupported path aliases stay unresolved.
					case 1:
						exports := exportedFrontendFunctions(candidates[0], exportName, result.Symbols)
						edge.Metadata["export_candidate_count"] = len(exports)
						switch len(exports) {
						case 1:
							edge.TargetKey = exports[0].Key
							edge.Resolution = "RESOLVED"
						case 0:
							// No unique explicitly exported FUNCTION symbol proves the target.
						default:
							edge.Resolution = "AMBIGUOUS"
						}
					default:
						edge.Resolution = "AMBIGUOUS"
					}
					result.Edges = append(result.Edges, edge)
				}
			}
		}
	}
}

func frontendImportedBindingShadowed(content, name string, scopes []frontendFunctionScope) bool {
	for _, scope := range scopes {
		if scope.name == name || frontendScopeHasParameter(content, scope, name) {
			return true
		}
	}

	declaration := regexp.MustCompile("(?m)\\b(?:const|let|var|class)\\s+" + regexp.QuoteMeta(name) + "\\b")
	for _, match := range declaration.FindAllStringIndex(content, -1) {
		if frontendCodeOffset(content, match[0]) {
			return true
		}
	}
	return false
}

func frontendScopeHasParameter(content string, scope frontendFunctionScope, name string) bool {
	start, end := scope.declarationOffset, scope.bodyStart
	if start < 0 || end > len(content) || start >= end {
		return false
	}

	if scope.boundaryOffset >= 0 && scope.boundaryOffset < len(content) &&
		strings.HasPrefix(content[scope.boundaryOffset:], "function") {
		open := strings.IndexByte(content[scope.boundaryOffset:end], '(')
		if open < 0 {
			return false
		}
		start = scope.boundaryOffset + open
		close := frontendMatchingDelimiter(content, start, '(', ')')
		if close < 0 || close > end {
			return true
		}
		return frontendContainsIdentifier(content[start+1:close], name)
	}

	// Arrow function parameters occur before the recognized => boundary.
	if scope.boundaryOffset < start || scope.boundaryOffset > len(content) {
		return false
	}
	prefix := content[start:scope.boundaryOffset]
	open := strings.LastIndexByte(prefix, '(')
	if open >= 0 {
		open += start
		close := frontendMatchingDelimiter(content, open, '(', ')')
		if close < 0 || close > scope.boundaryOffset {
			return true
		}
		return frontendContainsIdentifier(content[open+1:close], name)
	}

	// Support the simple single-identifier arrow parameter form.
	endOffset := scope.boundaryOffset
	for endOffset > start && (content[endOffset-1] == 32 || content[endOffset-1] == 9) {
		endOffset--
	}
	begin := endOffset
	for begin > start && frontendIdentifierByte(content[begin-1]) {
		begin--
	}
	return begin < endOffset && content[begin:endOffset] == name
}

func frontendIdentifierByte(value byte) bool {
	return value == '_' || value == '$' ||
		(value >= 'a' && value <= 'z') ||
		(value >= 'A' && value <= 'Z') ||
		(value >= '0' && value <= '9')
}

func frontendContainsIdentifier(content, name string) bool {
	for i := 0; i < len(content); {
		switch {
		case strings.HasPrefix(content[i:], "//"):
			i = skipJSLineComment(content, i)
		case strings.HasPrefix(content[i:], "/*"):
			i = skipJSBlockComment(content, i)
		case content[i] == 39 || content[i] == 34 || content[i] == 96:
			i = skipJSQuoted(content, i)
		case isJSIdentifierStart(content[i]):
			start := i
			i = skipJSIdentifier(content, i)
			if content[start:i] == name {
				return true
			}
		default:
			i++
		}
	}
	return false
}
