package codeindex

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

var (
	tsImportPattern = regexp.MustCompile("(?m)^[ \\t]*import\\s+(?:[^;\\n]*?\\s+from\\s+)?[\"']([^\"']+)[\"']")
	tsFunctionPattern = regexp.MustCompile("(?m)^[ \\t]*(?:export\\s+)?(?:default\\s+)?(?:async\\s+)?function\\s+([A-Za-z_$][A-Za-z0-9_$]*)\\s*\\(")
	tsClassPattern = regexp.MustCompile("(?m)^[ \\t]*(?:export\\s+)?(?:abstract\\s+)?class\\s+([A-Za-z_$][A-Za-z0-9_$]*)")
	tsTypePattern = regexp.MustCompile("(?m)^[ \\t]*(?:export\\s+)?(?:interface|type)\\s+([A-Za-z_$][A-Za-z0-9_$]*)")
	tsArrowPattern = regexp.MustCompile("(?m)^[ \\t]*(?:export\\s+)?(?:const|let|var)\\s+([A-Za-z_$][A-Za-z0-9_$]*)\\s*=\\s*(?:async\\s*)?(?:\\([^;\\n]*?\\)|[A-Za-z_$][A-Za-z0-9_$]*)\\s*=>")
	tsRoutePattern = regexp.MustCompile("(?i)\\b(?:router|app|server)\\.(get|post|put|patch|delete|all)\\s*\\(\\s*[\"']([^\"']+)[\"']")
)

type pendingEdge struct {
	edge Edge
}

func Analyze(files []SourceFile) Result {
	result := Result{
		ParserVersion: ParserVersion,
		Files:         make([]FileRecord, 0, len(files)),
		Symbols:       make([]Symbol, 0),
		Edges:         make([]Edge, 0),
		Warnings:      make([]string, 0),
	}
	pending := make([]pendingEdge, 0)

	for _, source := range files {
		language := languageForPath(source.Path)
		if language == "" {
			continue
		}
		record := FileRecord{
			Path: source.Path, BlobSHA: source.BlobSHA, ContentSHA256: source.ContentSHA256,
			Language: language, SizeBytes: int64(len(source.Content)), ParseStatus: "INDEXED",
		}
		fileKey := "file:" + source.Path
		fileName := path.Base(source.Path)
		result.Symbols = append(result.Symbols, Symbol{
			Key: fileKey, FilePath: source.Path, Kind: "FILE", Name: fileName,
			QualifiedName: source.Path, Language: language,
			LineStart: 1, LineEnd: lineCount(source.Content),
		})

		if !utf8.Valid(source.Content) || bytes.IndexByte(source.Content, 0) >= 0 {
			record.ParseStatus = "UNSUPPORTED"
			result.Partial = true
			result.Warnings = append(result.Warnings, source.Path+": binary or invalid UTF-8 content skipped")
			result.Files = append(result.Files, record)
			continue
		}

		switch language {
		case "GO":
			symbols, edges, warning := analyzeGo(source)
			result.Symbols = append(result.Symbols, symbols...)
			pending = append(pending, edges...)
			if warning != "" {
				record.ParseStatus = "PARSE_ERROR"
				result.Partial = true
				result.Warnings = append(result.Warnings, source.Path+": "+warning)
			}
		case "VUE", "TS", "TSX", "JS", "JSX":
			symbols, edges, warning := analyzeScript(source, language)
			result.Symbols = append(result.Symbols, symbols...)
			pending = append(pending, edges...)
			if warning != "" {
				record.ParseStatus = "PARTIAL"
				result.Partial = true
				result.Warnings = append(result.Warnings, source.Path+": "+warning)
			}
		case "PROTO":
			symbols, edges, warning := analyzeProto(source)
			result.Symbols = append(result.Symbols, symbols...)
			pending = append(pending, edges...)
			if warning != "" {
				record.ParseStatus = "PARTIAL"
				result.Partial = true
				result.Warnings = append(result.Warnings, source.Path+": "+warning)
			}
		}
		result.Files = append(result.Files, record)
	}

	// Syntax alone is not sufficient to resolve a call across package boundaries.
	// All call edges remain unresolved until AnalyzeWithModule has type information.
	for _, item := range pending {
		result.Edges = append(result.Edges, item.edge)
	}
	resolveProtoEdges(&result)
	linkGRPCInterfaces(files, &result)
	resolveAPIRouteMatches(&result)
	resolveFrontendRouteComponents(&result, files)
	resolveFrontendFunctionCalls(&result, files)
	resolveFrontendImportedFunctionCalls(&result, files)
	return result
}

func languageForPath(filePath string) string {
	switch strings.ToLower(path.Ext(filePath)) {
	case ".go":
		return "GO"
	case ".vue":
		return "VUE"
	case ".proto":
		return "PROTO"
	case ".ts":
		return "TS"
	case ".tsx":
		return "TSX"
	case ".js":
		return "JS"
	case ".jsx":
		return "JSX"
	default:
		return ""
	}
}

func analyzeGo(source SourceFile) ([]Symbol, []pendingEdge, string) {
	fset := token.NewFileSet()
	file, parseErr := parser.ParseFile(fset, source.Path, source.Content, parser.ParseComments|parser.AllErrors)
	if file == nil {
		if parseErr != nil {
			return nil, nil, parseErr.Error()
		}
		return nil, nil, "Go parser returned no syntax tree"
	}
	symbols := make([]Symbol, 0)
	edges := make([]pendingEdge, 0)
	fileKey := "file:" + source.Path
	nodeLines := func(node ast.Node) (int, int) {
		if node == nil {
			return 0, 0
		}
		return fset.Position(node.Pos()).Line, fset.Position(node.End()).Line
	}
	packageKey := "package:" + source.Path + ":" + file.Name.Name
	symbols = append(symbols, Symbol{
		Key: packageKey, FilePath: source.Path, Kind: "PACKAGE", Name: file.Name.Name,
		QualifiedName: packageKey, Language: "GO",
		LineStart: fset.Position(file.Name.Pos()).Line, LineEnd: fset.Position(file.Name.End()).Line,
	})

	for _, imported := range file.Imports {
		importPath, err := strconv.Unquote(imported.Path.Value)
		if err != nil {
			continue
		}
		edges = append(edges, pendingEdge{edge: Edge{
			SourceKey: fileKey, RelationType: "IMPORTS", TargetRef: importPath,
			Resolution: "UNRESOLVED", LineNumber: fset.Position(imported.Pos()).Line,
		}})
	}

	for _, declaration := range file.Decls {
		switch decl := declaration.(type) {
		case *ast.FuncDecl:
			name := decl.Name.Name
			qualified := name
			kind := "FUNCTION"
			signature := "func " + name
			if decl.Recv != nil && len(decl.Recv.List) > 0 {
				receiver := exprName(decl.Recv.List[0].Type)
				qualified = receiver + "." + name
				kind = "METHOD"
				signature = "func (" + receiver + ") " + name
			}
			start, end := nodeLines(decl)
			key := "go:" + source.Path + ":" + kind + ":" + qualified + ":" + strconv.Itoa(start)
			symbols = append(symbols, Symbol{
				Key: key, FilePath: source.Path, Kind: kind, Name: name,
				QualifiedName: qualified, Language: "GO", LineStart: start, LineEnd: end,
				Signature: signature,
			})
			if decl.Body != nil {
				sqlSymbols, sqlEdges := extractGoSQLOperations(source.Path, fset, file, decl, key)
				symbols = append(symbols, sqlSymbols...)
				edges = append(edges, sqlEdges...)
				groupPrefixes := staticRouteGroupPrefixes(decl.Body, decl.Type.Params)
				ast.Inspect(decl.Body, func(node ast.Node) bool {
				call, ok := node.(*ast.CallExpr)
				if !ok {
					return true
				}
				target := exprName(call.Fun)
				if target == "" {
					return true
				}
				line := fset.Position(call.Pos()).Line
				edge := Edge{
					SourceKey: key, RelationType: "CALLS", TargetRef: target,
					Resolution: "UNRESOLVED", LineNumber: line,
				}
				edges = append(edges, pendingEdge{edge: edge})

				if selector, ok := call.Fun.(*ast.SelectorExpr); ok && len(call.Args) > 0 {
					method := strings.ToUpper(selector.Sel.Name)
					if method == "GET" || method == "POST" || method == "PUT" ||
						method == "PATCH" || method == "DELETE" {
						if literal, ok := call.Args[0].(*ast.BasicLit); ok && literal.Kind == token.STRING {
							route, err := strconv.Unquote(literal.Value)
							if err == nil {
								route, routePathResolved := routePathForReceiver(selector.X, groupPrefixes, route)
								edges = append(edges, pendingEdge{edge: Edge{
									SourceKey: key, RelationType: "DECLARES_ROUTE",
									TargetRef: method + " " + route, Resolution: "UNRESOLVED",
									LineNumber: line,
									Metadata: map[string]any{"http_method": method, "route_path_resolved": routePathResolved},
								}})
								if len(call.Args) > 1 {
									handlerRef := exprName(call.Args[1])
									if handlerRef != "" {
										edges = append(edges, pendingEdge{edge: Edge{
											SourceKey: key, RelationType: "ROUTE_HANDLES",
											TargetRef: handlerRef, Resolution: "UNRESOLVED",
											LineNumber: line,
										}})
									}
								}
							}
						}
					}
				}
					return true
				})
			}

		case *ast.GenDecl:
			for _, spec := range decl.Specs {
				switch value := spec.(type) {
				case *ast.TypeSpec:
					start, end := nodeLines(value)
					kind := "TYPE"
					switch value.Type.(type) {
					case *ast.StructType:
						kind = "STRUCT"
					case *ast.InterfaceType:
						kind = "INTERFACE"
					}
					key := "go:" + source.Path + ":" + kind + ":" + value.Name.Name + ":" + strconv.Itoa(start)
					symbols = append(symbols, Symbol{
						Key: key, FilePath: source.Path, Kind: kind, Name: value.Name.Name,
						QualifiedName: value.Name.Name, Language: "GO", LineStart: start, LineEnd: end,
						Signature: "type " + value.Name.Name,
					})
					if structType, ok := value.Type.(*ast.StructType); ok {
						for _, field := range structType.Fields.List {
							fieldStart, fieldEnd := nodeLines(field)
							for _, fieldName := range field.Names {
								symbols = append(symbols, Symbol{
									Key: key + ".field:" + fieldName.Name + ":" + strconv.Itoa(fieldStart), FilePath: source.Path,
									Kind: "FIELD", Name: fieldName.Name,
									QualifiedName: value.Name.Name + "." + fieldName.Name,
									Language: "GO", LineStart: fieldStart, LineEnd: fieldEnd,
								})
							}
						}
					}
				case *ast.ValueSpec:
					for _, valueName := range value.Names {
						start, end := nodeLines(value)
						kind := "VAR"
						if decl.Tok == token.CONST {
							kind = "CONST"
						}
						symbols = append(symbols, Symbol{
							Key: "go:" + source.Path + ":" + kind + ":" + valueName.Name + ":" + strconv.Itoa(start),
							FilePath: source.Path, Kind: kind, Name: valueName.Name,
							QualifiedName: valueName.Name, Language: "GO",
							LineStart: start, LineEnd: end, Signature: kind + " " + valueName.Name,
						})
					}
				}
			}
		}
	}
	if parseErr != nil {
		return symbols, edges, parseErr.Error()
	}
	return symbols, edges, ""
}

func analyzeScript(source SourceFile, language string) ([]Symbol, []pendingEdge, string) {
	content := string(source.Content)
	if language == "VUE" {
		componentName := strings.TrimSuffix(path.Base(source.Path), path.Ext(source.Path))
		symbols := []Symbol{{
			Key: "vue:" + source.Path + ":COMPONENT:" + componentName, FilePath: source.Path,
			Kind: "COMPONENT", Name: componentName, QualifiedName: componentName,
			Language: "VUE", LineStart: 1, LineEnd: lineCount(source.Content),
		}}
		script, lineOffset, ok := extractVueScript(content)
		if !ok {
			return symbols, nil, "no script block found; component shell indexed only"
		}
		componentKey := "vue:" + source.Path + ":COMPONENT:" + componentName
		inner, edges, warning := analyzeTSLike(source.Path, script, language, lineOffset, componentKey)
		return append(symbols, inner...), edges, warning
	}
	return analyzeTSLike(source.Path, content, language, 0)
}

func extractVueScript(content string) (string, int, bool) {
	lower := strings.ToLower(content)
	start := strings.Index(lower, "<script")
	if start < 0 {
		return "", 0, false
	}
	openEnd := strings.Index(content[start:], ">")
	if openEnd < 0 {
		return "", 0, false
	}
	bodyStart := start + openEnd + 1
	closeRel := strings.Index(strings.ToLower(content[bodyStart:]), "</script>")
	if closeRel < 0 {
		return "", 0, false
	}
	bodyEnd := bodyStart + closeRel
	lineOffset := bytes.Count([]byte(content[:bodyStart]), []byte{'\n'})
	return content[bodyStart:bodyEnd], lineOffset, true
}

func analyzeTSLike(filePath, content, language string, lineOffset int, ownerKeys ...string) ([]Symbol, []pendingEdge, string) {
	symbols := make([]Symbol, 0)
	edges := make([]pendingEdge, 0)
	fileKey := "file:" + filePath
	addSymbol := func(kind, name string, position int, signature string) {
		line := lineAt(content, position) + lineOffset
		key := strings.ToLower(language) + ":" + filePath + ":" + kind + ":" + name + ":" + strconv.Itoa(line)
		symbols = append(symbols, Symbol{
			Key: key, FilePath: filePath, Kind: kind, Name: name, QualifiedName: name,
			Language: language, LineStart: line, LineEnd: line, Signature: signature,
		})
	}

	for _, match := range tsImportPattern.FindAllStringSubmatchIndex(content, -1) {
		target := content[match[2]:match[3]]
		edges = append(edges, pendingEdge{edge: Edge{
			SourceKey: fileKey, RelationType: "IMPORTS", TargetRef: target,
			Resolution: "UNRESOLVED", LineNumber: lineAt(content, match[0]) + lineOffset,
		}})
	}
	for _, match := range tsFunctionPattern.FindAllStringSubmatchIndex(content, -1) {
		name := content[match[2]:match[3]]
		addSymbol("FUNCTION", name, match[0], "function "+name)
	}
	for _, match := range tsClassPattern.FindAllStringSubmatchIndex(content, -1) {
		name := content[match[2]:match[3]]
		addSymbol("CLASS", name, match[0], "class "+name)
	}
	for _, match := range tsTypePattern.FindAllStringSubmatchIndex(content, -1) {
		name := content[match[2]:match[3]]
		kind := "TYPE"
		if strings.Contains(content[match[0]:match[1]], "interface") {
			kind = "INTERFACE"
		}
		addSymbol(kind, name, match[0], kind+" "+name)
	}
	for _, match := range tsArrowPattern.FindAllStringSubmatchIndex(content, -1) {
		name := content[match[2]:match[3]]
		addSymbol("FUNCTION", name, match[0], name+" = (...) =>")
	}
	for _, match := range tsRoutePattern.FindAllStringSubmatchIndex(content, -1) {
		method := strings.ToUpper(content[match[2]:match[3]])
		route := content[match[4]:match[5]]
		edges = append(edges, pendingEdge{edge: Edge{
			SourceKey: fileKey, RelationType: "DECLARES_ROUTE", TargetRef: method + " " + route,
			Resolution: "UNRESOLVED", LineNumber: lineAt(content, match[0]) + lineOffset,
		}})
	}
	apiOwnerKey := fileKey
	if len(ownerKeys) > 0 && ownerKeys[0] != "" {
		apiOwnerKey = ownerKeys[0]
	}
	apiSymbols, apiEdges := extractFrontendAPICallSymbols(filePath, content, language, lineOffset, apiOwnerKey)
	symbols = append(symbols, apiSymbols...)
	functionEdges := resolveFrontendAPICallOwners(filePath, content, language, lineOffset, apiOwnerKey, symbols, apiSymbols, apiEdges)
	functionEdges = append(functionEdges, resolveFrontendLocalFunctionCalls(filePath, content, language, lineOffset, symbols)...)
	edges = append(edges, apiEdges...)
	edges = append(edges, functionEdges...)

	routeSymbols, routeEdges := extractFrontendRoutes(filePath, content, language, lineOffset)
	symbols = append(symbols, routeSymbols...)
	edges = append(edges, routeEdges...)
	if language == "VUE" && len(symbols) == 0 {
		return symbols, edges, "script block found but no supported declarations were recognized"
	}
	return symbols, edges, ""
}

func lineAt(content string, byteOffset int) int {
	if byteOffset < 0 {
		return 1
	}
	if byteOffset > len(content) {
		byteOffset = len(content)
	}
	return 1 + bytes.Count([]byte(content[:byteOffset]), []byte{'\n'})
}

func lineCount(content []byte) int {
	if len(content) == 0 {
		return 1
	}
	return 1 + bytes.Count(content, []byte{'\n'})
}

func exprName(expr ast.Expr) string {
	switch value := expr.(type) {
	case *ast.Ident:
		return value.Name
	case *ast.SelectorExpr:
		prefix := exprName(value.X)
		if prefix == "" {
			return value.Sel.Name
		}
		return prefix + "." + value.Sel.Name
	case *ast.IndexExpr:
		return exprName(value.X)
	case *ast.IndexListExpr:
		return exprName(value.X)
	case *ast.StarExpr:
		return "*" + exprName(value.X)
	case *ast.ParenExpr:
		return exprName(value.X)
	case *ast.FuncLit:
		return "function_literal"
	default:
		return ""
	}
}
