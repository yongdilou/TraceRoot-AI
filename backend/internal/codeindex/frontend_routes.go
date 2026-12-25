package codeindex

import (
	"path"
	"strconv"
	"strings"
)

type frontendToken struct {
	text       string
	start, end int
	kind       byte // 'i' identifier, 's' string, 'p' punctuation
}

type frontendProperty struct {
	value []frontendToken
}

func lexFrontend(content string) []frontendToken {
	tokens := make([]frontendToken, 0, len(content)/3)
	for i := 0; i < len(content); {
		switch {
		case content[i] == ' ' || content[i] == '\t' || content[i] == '\r' || content[i] == '\n':
			i++
		case strings.HasPrefix(content[i:], "//"):
			i = skipJSLineComment(content, i)
		case strings.HasPrefix(content[i:], "/*"):
			i = skipJSBlockComment(content, i)
		case content[i] == '\'' || content[i] == '"' || content[i] == 96:
			start := i
			i = skipJSQuoted(content, i)
			tokens = append(tokens, frontendToken{text: content[start:i], start: start, end: i, kind: 's'})
		case isJSIdentifierStart(content[i]):
			start := i
			i = skipJSIdentifier(content, i)
			tokens = append(tokens, frontendToken{text: content[start:i], start: start, end: i, kind: 'i'})
		default:
			tokens = append(tokens, frontendToken{text: content[i : i+1], start: i, end: i + 1, kind: 'p'})
			i++
		}
	}
	return tokens
}

func frontendString(token frontendToken) (string, bool) {
	if token.kind != 's' || len(token.text) < 2 {
		return "", false
	}
	quote := token.text[0]
	value := token.text[1 : len(token.text)-1]
	if quote == 96 {
		if strings.Contains(value, string([]byte{36, '{'})) {
			return "", false
		}
		return value, true
	}
	decoded, err := strconv.Unquote(token.text)
	if err != nil {
		return decodeJSString(token.text), true
	}
	return decoded, true
}

func matchingFrontendToken(tokens []frontendToken, start int, open, close string) int {
	if start < 0 || start >= len(tokens) || tokens[start].text != open {
		return -1
	}
	depth := 0
	for i := start; i < len(tokens); i++ {
		switch tokens[i].text {
		case open:
			depth++
		case close:
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func frontendValueEnd(tokens []frontendToken, start, objectEnd int) int {
	paren, bracket, brace := 0, 0, 0
	for i := start; i < objectEnd; i++ {
		switch tokens[i].text {
		case "(":
			paren++
		case ")":
			if paren > 0 { paren-- }
		case "[":
			bracket++
		case "]":
			if bracket > 0 { bracket-- }
		case "{":
			brace++
		case "}":
			if brace > 0 { brace-- } else if paren == 0 && bracket == 0 { return i }
		case ",":
			if paren == 0 && bracket == 0 && brace == 0 { return i }
		}
	}
	return objectEnd
}

func frontendObjectProperties(tokens []frontendToken, open, close int) map[string]frontendProperty {
	properties := make(map[string]frontendProperty)
	for i := open + 1; i < close; {
		if tokens[i].text == "," {
			i++
			continue
		}
		if tokens[i].text == "..." {
			i = frontendValueEnd(tokens, i+1, close)
			continue
		}
		key := ""
		if tokens[i].kind == 'i' {
			key = tokens[i].text
		} else if value, ok := frontendString(tokens[i]); ok {
			key = value
		}
		if key == "" {
			i = frontendValueEnd(tokens, i+1, close)
			continue
		}
		cursor := i + 1
		if cursor < close && tokens[cursor].text == "?" { cursor++ }
		if cursor >= close || tokens[cursor].text != ":" {
			i = frontendValueEnd(tokens, cursor, close)
			continue
		}
		valueStart := cursor + 1
		valueEnd := frontendValueEnd(tokens, valueStart, close)
		if valueEnd > valueStart {
			properties[key] = frontendProperty{value: tokens[valueStart:valueEnd]}
		}
		i = valueEnd + 1
	}
	return properties
}

func parseFrontendImports(tokens []frontendToken, content string) map[string]string {
	imports := make(map[string]string)
	for i := 0; i < len(tokens); i++ {
		if tokens[i].text != "import" || i+1 >= len(tokens) || tokens[i+1].text == "(" {
			continue
		}
		from := -1
		braceDepth := 0
		for j := i + 1; j < len(tokens) && j < i+160; j++ {
			switch tokens[j].text {
			case "{":
				braceDepth++
			case "}":
				if braceDepth > 0 { braceDepth-- }
			case "from":
				from = j
			case ";":
				j = len(tokens)
			}
			if from >= 0 { break }
			if j > i+1 && braceDepth == 0 && tokens[j].text != "from" && strings.Contains(content[tokens[j-1].end:tokens[j].start], "\n") {
				break
			}
		}
		if from < 0 || from+1 >= len(tokens) {
			continue
		}
		module, ok := frontendString(tokens[from+1])
		if !ok || module == "" {
			continue
		}
		prefix := tokens[i+1 : from]
		if len(prefix) == 0 { continue }
		if prefix[0].kind == 'i' && prefix[0].text != "type" {
			imports[prefix[0].text] = module
		}
		for j := 0; j < len(prefix); j++ {
			if prefix[j].text == "*" && j+2 < len(prefix) && prefix[j+1].text == "as" && prefix[j+2].kind == 'i' {
				imports[prefix[j+2].text] = module
			}
			if prefix[j].text != "{" { continue }
			end := matchingFrontendToken(prefix, j, "{", "}")
			if end < 0 { break }
			for k := j+1; k < end; {
				next := k
				for next < end && prefix[next].text != "," { next++ }
				local := ""
				for q := k; q < next; q++ {
					if prefix[q].kind == 'i' && prefix[q].text != "type" && prefix[q].text != "as" {
						local = prefix[q].text
					}
				}
				if local != "" { imports[local] = module }
				k = next + 1
			}
		}
		i = from + 1
	}
	return imports
}

func routeArrayOpeners(tokens []frontendToken) []int {
	var openers []int
	for i := 0; i+2 < len(tokens); i++ {
		if tokens[i].text == "routes" && tokens[i+1].text == ":" && tokens[i+2].text == "[" {
			openers = append(openers, i+2)
			continue
		}
		if tokens[i].text != "const" && tokens[i].text != "let" && tokens[i].text != "var" {
			continue
		}
		if i+1 >= len(tokens) || tokens[i+1].kind != 'i' {
			continue
		}
		name := strings.ToLower(tokens[i+1].text)
		if !strings.HasSuffix(name, "routes") && !strings.HasSuffix(name, "routerecords") {
			continue
		}
		for j := i+2; j < len(tokens) && j < i+80 && tokens[j].text != ";" && tokens[j].text != "="; j++ {
			// Type annotations are tolerated; the initializer is located below.
		}
		eq := -1
		for j := i+2; j < len(tokens) && j < i+100; j++ {
			if tokens[j].text == "=" { eq = j; break }
			if tokens[j].text == ";" { break }
		}
		if eq >= 0 && eq+1 < len(tokens) && tokens[eq+1].text == "[" {
			openers = append(openers, eq+1)
		}
	}
	return openers
}

type parsedFrontendRoute struct {
	ordinal   int
	path      string
	pathKnown bool
	name      string
	module    string
	component string
	lazy      bool
	line      int
	endLine   int
	children  []parsedFrontendRoute
}

func routeComponentReference(value []frontendToken, imports map[string]string) (module, component string, lazy bool, known bool) {
	for i := 0; i+2 < len(value); i++ {
		if value[i].text == "import" && value[i+1].text == "(" {
			if spec, ok := frontendString(value[i+2]); ok {
				return spec, "", true, true
			}
			return "", "", true, false
		}
	}
	if len(value) == 1 && value[0].kind == 'i' {
		component = value[0].text
		if spec, ok := imports[component]; ok {
			return spec, component, false, true
		}
		return "", component, false, false
	}
	return "", "dynamic component expression", false, false
}

func parseFrontendRouteObjects(content, filePath string, tokens []frontendToken, arrayOpen, arrayClose int, imports map[string]string, parentPath string, parentKnown bool, lineOffset int, ordinal *int) []parsedFrontendRoute {
	var routes []parsedFrontendRoute
	for i := arrayOpen + 1; i < arrayClose; {
		if tokens[i].text != "{" {
			i++
			continue
		}
		close := matchingFrontendToken(tokens, i, "{", "}")
		if close < 0 || close > arrayClose {
			break
		}
		properties := frontendObjectProperties(tokens, i, close)
		current := parsedFrontendRoute{
			path: parentPath, pathKnown: parentKnown,
			line: lineAt(content, tokens[i].start) + lineOffset,
			endLine: lineAt(content, tokens[close].end) + lineOffset,
		}
		if prop, ok := properties["path"]; ok {
			if value, static := frontendString(firstFrontendToken(prop.value)); static {
				current.path, current.pathKnown = joinVueRoutePath(parentPath, value), parentKnown
				if value != "" && parentKnown { current.pathKnown = true }
			} else {
				current.path, current.pathKnown = "", false
			}
		}
		if prop, ok := properties["name"]; ok {
			if value, static := frontendString(firstFrontendToken(prop.value)); static { current.name = value }
		}
		if prop, ok := properties["component"]; ok {
			current.module, current.component, current.lazy, _ = routeComponentReference(prop.value, imports)
		}
		*ordinal = *ordinal + 1
		current.ordinal = *ordinal
		routes = append(routes, current)

		if children, ok := properties["children"]; ok && len(children.value) > 0 && children.value[0].text == "[" {
			childOpen := -1
			for j := arrayOpen+1; j < close; j++ {
				if tokens[j].start == children.value[0].start { childOpen=j;break }
			}
			if childOpen >= 0 {
				childClose := matchingFrontendToken(tokens, childOpen, "[", "]")
				if childClose > childOpen {
					routes = append(routes, parseFrontendRouteObjects(content,filePath,tokens,childOpen,childClose,imports,current.path,current.pathKnown,lineOffset,ordinal)...)
				}
			}
		}
		i = close + 1
	}
	return routes
}

func firstFrontendToken(tokens []frontendToken) frontendToken {
	if len(tokens)==0 { return frontendToken{} }
	return tokens[0]
}

func extractFrontendRoutes(filePath, content, language string, lineOffset int) ([]Symbol, []pendingEdge) {
	tokens := lexFrontend(content)
	if len(tokens)==0 { return nil,nil }
	imports := parseFrontendImports(tokens, content)
	var symbols []Symbol
	var edges []pendingEdge
	ordinal := 0
	seenArrays := make(map[int]bool)
	for _, open := range routeArrayOpeners(tokens) {
		if seenArrays[open] { continue }
		seenArrays[open] = true
		close := matchingFrontendToken(tokens,open,"[","]")
		if close < 0 { continue }
		routes := parseFrontendRouteObjects(content,filePath,tokens,open,close,imports,"",true,lineOffset,&ordinal)
		for _, route := range routes {
			name := route.name
			if name == "" { name = route.path }
			if name == "" { name = "dynamic@" + strconv.Itoa(route.line) }
			key := "frontend:" + filePath + ":FRONTEND_ROUTE:" + strconv.Itoa(route.line) + ":" + strconv.Itoa(route.ordinal)
			symbols = append(symbols,Symbol{
				Key:key,FilePath:filePath,Kind:"FRONTEND_ROUTE",Name:name,
				QualifiedName:filePath+"#"+name,Language:language,LineStart:route.line,LineEnd:route.endLine,
				Signature:"route "+route.path,
				Metadata:map[string]any{"route_path":route.path,"route_path_resolved":route.pathKnown,"route_name":route.name},
			})
			if route.module != "" || route.component != "" {
				targetRef := route.module
				if targetRef == "" { targetRef = route.component }
				edges = append(edges,pendingEdge{edge:Edge{
					SourceKey:key,RelationType:"ROUTES_TO_COMPONENT",TargetRef:targetRef,
					Resolution:"UNRESOLVED",LineNumber:route.line,
					Metadata:map[string]any{
						"route_path":route.path,"component_module":route.module,
						"component_alias":route.component,"lazy_import":route.lazy,
						"match_basis":"literal_import_or_static_import_alias",
					},
				}})
			}
		}
	}
	return symbols,edges
}

func joinVueRoutePath(parent, child string) string {
	child = strings.TrimSpace(child)
	if strings.HasPrefix(child,"/") { return path.Clean(child) }
	if child == "" { return parent }
	if parent == "" { return path.Clean("/"+child) }
	return path.Clean(strings.TrimRight(parent,"/")+"/"+child)
}

func resolveFrontendRouteComponents(result *Result, files []SourceFile) {
	if result == nil { return }
	fileSet := make(map[string]bool,len(files))
	components := make(map[string][]string)
	for _, file := range files { fileSet[file.Path]=true }
	for _, symbol := range result.Symbols {
		if symbol.Kind == "COMPONENT" { components[symbol.FilePath]=append(components[symbol.FilePath],symbol.Key) }
	}
	for i := range result.Edges {
		edge := &result.Edges[i]
		if edge.RelationType != "ROUTES_TO_COMPONENT" { continue }
		sourceFile := ""
		for _, symbol := range result.Symbols {
			if symbol.Key == edge.SourceKey { sourceFile=symbol.FilePath;break }
		}
		spec,_ := edge.Metadata["component_module"].(string)
		if spec == "" { continue }
		candidates := resolveRelativeFrontendModule(sourceFile,spec,fileSet)
		switch len(candidates) {
		case 0:
			edge.Resolution = "UNRESOLVED"
		case 1:
			targets := components[candidates[0]]
			if len(targets)==1 {
				edge.TargetKey=targets[0]
				edge.Resolution="RESOLVED"
			} else if len(targets)>1 {
				edge.Resolution="AMBIGUOUS"
			}
		default:
			edge.Resolution="AMBIGUOUS"
		}
	}
}

func resolveRelativeFrontendModule(sourceFile,spec string,fileSet map[string]bool) []string {
	if !strings.HasPrefix(spec,"./") && !strings.HasPrefix(spec,"../") { return nil }
	base:=path.Clean(path.Join(path.Dir(sourceFile),spec))
	if base==".." || strings.HasPrefix(base,"../") { return nil }
	if path.Ext(base)!="" {
		if fileSet[base] { return []string{base} }
		return nil
	}
	extensions:=[]string{".vue",".tsx",".ts",".jsx",".js"}
	var candidates []string
	for _,ext:=range extensions {
		candidate:=base+ext
		if fileSet[candidate] { candidates=append(candidates,candidate) }
	}
	for _,ext:=range extensions {
		candidate:=path.Join(base,"index"+ext)
		if fileSet[candidate] { candidates=append(candidates,candidate) }
	}
	return candidates
}
