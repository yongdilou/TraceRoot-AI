package codeindex

import (
	"path"
	"regexp"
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
				if strings.HasPrefix(binding, "type ") || strings.HasPrefix(binding, "type\\t") {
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
