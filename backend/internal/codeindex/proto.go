package codeindex

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"sort"
	"strconv"
	"strings"
)

type protoToken struct {
	text string
	line int
}

func tokenizeProto(src []byte) ([]protoToken, error) {
	out := make([]protoToken, 0, len(src)/4)
	line := 1
	for i := 0; i < len(src); {
		c := src[i]
		if c == '\n' {
			line++
			i++
			continue
		}
		if c == ' ' || c == '\t' || c == '\r' || c == '\f' {
			i++
			continue
		}
		if c == '/' && i+1 < len(src) && src[i+1] == '/' {
			i += 2
			for i < len(src) && src[i] != '\n' {
				i++
			}
			continue
		}
		if c == '/' && i+1 < len(src) && src[i+1] == '*' {
			i += 2
			closed := false
			for i < len(src) {
				if src[i] == '\n' {
					line++
				}
				if src[i] == '*' && i+1 < len(src) && src[i+1] == '/' {
					i += 2
					closed = true
					break
				}
				i++
			}
			if !closed {
				return nil, errProtoSyntax
			}
			continue
		}
		startLine := line
		if c == '"' || c == '\'' {
			quote, start, escaped, closed := c, i, false, false
			i++
			for i < len(src) {
				current := src[i]
				if current == '\n' {
					line++
				}
				if escaped {
					escaped = false
					i++
					continue
				}
				if current == '\\' {
					escaped = true
					i++
					continue
				}
				if current == quote {
					i++
					closed = true
					break
				}
				i++
			}
			if !closed {
				return nil, errProtoSyntax
			}
			out = append(out, protoToken{text: string(src[start:i]), line: startLine})
			continue
		}
		if protoIdentStart(c) || (c >= '0' && c <= '9') {
			start := i
			i++
			for i < len(src) && (protoIdentPart(src[i]) || src[i] == '.') {
				i++
			}
			out = append(out, protoToken{text: string(src[start:i]), line: startLine})
			continue
		}
		out = append(out, protoToken{text: string(c), line: startLine})
		i++
	}
	return out, nil
}

var errProtoSyntax = &protoSyntaxError{}
type protoSyntaxError struct{}
func (*protoSyntaxError) Error() string { return "invalid or unterminated Protobuf token" }

func protoIdentStart(c byte) bool {
	return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}
func protoIdentPart(c byte) bool {
	return protoIdentStart(c) || (c >= '0' && c <= '9')
}

func analyzeProto(source SourceFile) ([]Symbol, []pendingEdge, string) {
	tokens, err := tokenizeProto(source.Content)
	if err != nil {
		return nil, nil, err.Error()
	}
	fileKey := "file:" + source.Path
	symbols := make([]Symbol, 0)
	edges := make([]pendingEdge, 0)
	pkg := ""

	for i := 0; i < len(tokens); {
		switch tokens[i].text {
		case "package":
			if i+1 < len(tokens) {
				pkg = strings.TrimSuffix(tokens[i+1].text, ";")
			}
			i += 2
		case "import":
			j := i + 1
			if j < len(tokens) && (tokens[j].text == "public" || tokens[j].text == "weak") {
				j++
			}
			if j < len(tokens) {
				importPath, unquoteErr := strconv.Unquote(tokens[j].text)
				if unquoteErr == nil && importPath != "" {
					edges = append(edges, pendingEdge{edge: Edge{
						SourceKey: fileKey, RelationType: "IMPORTS_PROTO", TargetRef: importPath,
						Resolution: "UNRESOLVED", LineNumber: tokens[i].line,
					}})
				}
				i = j + 1
			} else {
				i++
			}
		case "message", "enum":
			if i+1 >= len(tokens) {
				return symbols, edges, "incomplete " + tokens[i].text + " declaration"
			}
			name := tokens[i+1].text
			open := findProtoBrace(tokens, i+2)
			close := matchingProtoBrace(tokens, open)
			if open < 0 || close < 0 {
				return symbols, edges, "missing or unclosed body for " + tokens[i].text + " " + name
			}
			kind := "PROTO_MESSAGE"
			if tokens[i].text == "enum" {
				kind = "PROTO_ENUM"
			}
			qualified := name
			if pkg != "" {
				qualified = pkg + "." + name
			}
			key := "proto:" + source.Path + ":" + kind + ":" + qualified + ":" + strconv.Itoa(tokens[i].line)
			symbols = append(symbols, Symbol{
				Key: key, FilePath: source.Path, Kind: kind, Name: name,
				QualifiedName: qualified, Language: "PROTO",
				LineStart: tokens[i].line, LineEnd: tokens[close].line,
				Signature: strings.ToLower(strings.TrimPrefix(kind, "PROTO_")) + " " + qualified,
				Metadata: map[string]any{"proto_package": pkg, "proto_full_name": qualified},
			})
			i = close + 1
		case "service":
			if i+1 >= len(tokens) {
				return symbols, edges, "incomplete service declaration"
			}
			service := tokens[i+1].text
			open := findProtoBrace(tokens, i+2)
			close := matchingProtoBrace(tokens, open)
			if open < 0 || close < 0 {
				return symbols, edges, "missing or unclosed service body for " + service
			}
			qualified := service
			if pkg != "" {
				qualified = pkg + "." + service
			}
			serviceKey := "proto:" + source.Path + ":PROTO_SERVICE:" + qualified + ":" + strconv.Itoa(tokens[i].line)
			symbols = append(symbols, Symbol{
				Key: serviceKey, FilePath: source.Path, Kind: "PROTO_SERVICE", Name: service,
				QualifiedName: qualified, Language: "PROTO",
				LineStart: tokens[i].line, LineEnd: tokens[close].line,
				Signature: "service " + qualified,
				Metadata: map[string]any{"proto_package": pkg, "service_name": service},
			})
			for j := open + 1; j < close; {
				if tokens[j].text == "rpc" {
					rpc, next, parseErr := parseProtoRPC(source.Path, pkg, service, serviceKey, tokens, j)
					if parseErr != "" {
						return symbols, edges, parseErr
					}
					symbols = append(symbols, rpc.symbol)
					edges = append(edges, rpc.edges...)
					j = next
					continue
				}
				if tokens[j].text == "{" {
					if end := matchingProtoBrace(tokens, j); end > j {
						j = end + 1
						continue
					}
				}
				j++
			}
			i = close + 1
		default:
			i++
		}
	}
	return symbols, edges, ""
}

type parsedProtoRPC struct {
	symbol Symbol
	edges []pendingEdge
}

func parseProtoRPC(filePath, pkg, service, serviceKey string, tokens []protoToken, start int) (parsedProtoRPC, int, string) {
	if start+1 >= len(tokens) {
		return parsedProtoRPC{}, start+1, "incomplete rpc declaration"
	}
	method := tokens[start+1].text
	request, clientStream, afterRequest, ok := readProtoTypeInParens(tokens, start+2)
	if !ok {
		return parsedProtoRPC{}, start+1, "invalid request type in rpc " + method
	}
	i := afterRequest
	for i < len(tokens) && tokens[i].text != "returns" && tokens[i].text != ";" && tokens[i].text != "}" {
		i++
	}
	if i >= len(tokens) || tokens[i].text != "returns" {
		return parsedProtoRPC{}, start+1, "missing returns in rpc " + method
	}
	response, serverStream, afterResponse, ok := readProtoTypeInParens(tokens, i+1)
	if !ok {
		return parsedProtoRPC{}, start+1, "invalid response type in rpc " + method
	}
	end := protoStatementEnd(tokens, afterResponse)
	lineEnd := tokens[start].line
	if end > start && end-1 < len(tokens) {
		lineEnd = tokens[end-1].line
	}
	qualified := service + "." + method
	key := "proto:" + filePath + ":PROTO_RPC:" + qualified + ":" + strconv.Itoa(tokens[start].line)
	symbol := Symbol{
		Key: key, FilePath: filePath, Kind: "PROTO_RPC", Name: method,
		QualifiedName: qualified, Language: "PROTO",
		LineStart: tokens[start].line, LineEnd: lineEnd,
		Signature: "rpc " + method + "(" + protoStream(clientStream) + request + ") returns (" + protoStream(serverStream) + response + ")",
		Metadata: map[string]any{
			"proto_package": pkg, "service_name": service, "request_type": request, "response_type": response,
			"client_streaming": clientStream, "server_streaming": serverStream,
		},
	}
	return parsedProtoRPC{symbol: symbol, edges: []pendingEdge{
		{edge: Edge{SourceKey: serviceKey, TargetKey: key, RelationType: "DECLARES_PROTO_RPC", TargetRef: qualified, Resolution: "RESOLVED", LineNumber: tokens[start].line}},
		{edge: Edge{SourceKey: key, TargetRef: request, RelationType: "RPC_REQUEST", Resolution: "UNRESOLVED", LineNumber: tokens[start].line}},
		{edge: Edge{SourceKey: key, TargetRef: response, RelationType: "RPC_RESPONSE", Resolution: "UNRESOLVED", LineNumber: tokens[start].line}},
	}}, end, ""
}

func protoStream(value bool) string {
	if value { return "stream " }
	return ""
}

func readProtoTypeInParens(tokens []protoToken, start int) (string, bool, int, bool) {
	if start >= len(tokens) || tokens[start].text != "(" { return "", false, start, false }
	i := start+1
	stream := false
	if i < len(tokens) && tokens[i].text == "stream" {
		stream = true
		i++
	}
	if i >= len(tokens) { return "", stream, start, false }
	name := ""
	if tokens[i].text == "." { name="."; i++ }
	if i >= len(tokens) || !protoIdentStart(tokens[i].text[0]) { return "", stream, start, false }
	name += tokens[i].text
	i++
	for i+1 < len(tokens) && tokens[i].text == "." && protoIdentStart(tokens[i+1].text[0]) {
		name += "." + tokens[i+1].text
		i += 2
	}
	if i >= len(tokens) || tokens[i].text != ")" { return "", stream, start, false }
	return name, stream, i+1, true
}

func findProtoBrace(tokens []protoToken, start int) int {
	for i:=start; i<len(tokens); i++ {
		if tokens[i].text=="{" { return i }
		if tokens[i].text==";" || tokens[i].text=="}" { return -1 }
	}
	return -1
}

func matchingProtoBrace(tokens []protoToken, open int) int {
	if open<0 || open>=len(tokens) || tokens[open].text!="{" { return -1 }
	depth:=0
	for i:=open;i<len(tokens);i++ {
		if tokens[i].text=="{" { depth++ }
		if tokens[i].text=="}" {
			depth--
			if depth==0 { return i }
		}
	}
	return -1
}

func protoStatementEnd(tokens []protoToken, start int) int {
	brace,paren,bracket:=0,0,0
	for i:=start;i<len(tokens);i++ {
		switch tokens[i].text {
		case "{": brace++
		case "}":
			if brace==0 { return i }
			brace--
		case "(": paren++
		case ")": if paren>0 { paren-- }
		case "[": bracket++
		case "]": if bracket>0 { bracket-- }
		case ";":
			if brace==0 && paren==0 && bracket==0 { return i+1 }
		}
	}
	return len(tokens)
}

func resolveProtoEdges(result *Result) {
	messagesByFull := make(map[string][]string)
	filesByPath := make(map[string]string)
	filePaths := make(map[string]string)
	symbolsByKey := make(map[string]Symbol)
	for _, sym := range result.Symbols {
		symbolsByKey[sym.Key] = sym
		if sym.Kind == "FILE" {
			filesByPath[sym.FilePath] = sym.Key
			filePaths[sym.Key] = sym.FilePath
		}
		if sym.Kind == "PROTO_MESSAGE" {
			full := strings.TrimPrefix(protoMeta(sym.Metadata, "proto_full_name"), ".")
			messagesByFull[full] = append(messagesByFull[full], sym.Key)
		}
	}
	for i := range result.Edges {
		edge := &result.Edges[i]
		switch edge.RelationType {
		case "RPC_REQUEST", "RPC_RESPONSE":
			ref := strings.TrimPrefix(strings.TrimSpace(edge.TargetRef), ".")
			candidates := messagesByFull[ref]
			if !strings.Contains(ref, ".") {
				sourcePackage := protoMeta(symbolsByKey[edge.SourceKey].Metadata, "proto_package")
				if sourcePackage != "" {
					// An unqualified type is resolved only in the declaring proto package.
					candidates = messagesByFull[sourcePackage+"."+ref]
				} else {
					candidates = messagesByFull[ref]
				}
			}
			if len(candidates) == 1 {
				edge.TargetKey = candidates[0]
				edge.Resolution = "RESOLVED"
			} else if len(candidates) > 1 {
				edge.Resolution = "AMBIGUOUS"
			}
		case "IMPORTS_PROTO":
			source := filePaths[edge.SourceKey]
			candidate := path.Clean(path.Join(path.Dir(source), edge.TargetRef))
			target := filesByPath[edge.TargetRef]
			if target == "" {
				target = filesByPath[candidate]
			}
			if target != "" {
				edge.TargetKey = target
				edge.Resolution = "RESOLVED"
			}
		}
	}
}

func protoMeta(meta map[string]any,key string) string {
	if meta==nil { return "" }
	value,_:=meta[key].(string)
	return value
}

func protoLeaf(value string) string {
	value=strings.TrimPrefix(strings.TrimSpace(value),".")
	parts:=strings.Split(value,".")
	return parts[len(parts)-1]
}

func linkGRPCInterfaces(files []SourceFile, result *Result) {
	messageCounts := make(map[string]int)
	messageNames := make(map[string]bool)
	rpcs := make(map[string][]Symbol)
	for _, sym := range result.Symbols {
		if sym.Kind == "PROTO_MESSAGE" {
			messageCounts[sym.Name]++
		}
		if sym.Kind == "PROTO_RPC" {
			key := protoMeta(sym.Metadata, "service_name") + "." + sym.Name
			rpcs[key] = append(rpcs[key], sym)
		}
	}
	for name, count := range messageCounts {
		if count == 1 {
			messageNames[name] = true
		}
	}
	if len(rpcs)==0 { return }
	for _,source:=range files {
		if !strings.HasSuffix(strings.ToLower(source.Path),"_grpc.pb.go") { continue }
		fset:=token.NewFileSet()
		file,err:=parser.ParseFile(fset,source.Path,source.Content,0)
		if err!=nil || file==nil { continue }
		for _,decl:=range file.Decls {
			gen,ok:=decl.(*ast.GenDecl)
			if !ok || gen.Tok!=token.TYPE { continue }
			for _,spec:=range gen.Specs {
				ts,ok:=spec.(*ast.TypeSpec)
				if !ok { continue }
				role,service:="",""
				if strings.HasSuffix(ts.Name.Name,"Server") { role="SERVER";service=strings.TrimSuffix(ts.Name.Name,"Server") }
				if strings.HasSuffix(ts.Name.Name,"Client") { role="CLIENT";service=strings.TrimSuffix(ts.Name.Name,"Client") }
				if role=="" { continue }
				iface,ok:=ts.Type.(*ast.InterfaceType)
				if !ok || iface.Methods==nil { continue }
				for _,field:=range iface.Methods.List {
					fn,ok:=field.Type.(*ast.FuncType)
					if !ok || len(field.Names)!=1 { continue }
					method:=field.Names[0].Name
					candidates:=rpcs[service+"."+method]
					if len(candidates)==0 { continue }
					req:=firstProtoType(fn.Params,messageNames)
					resp:=firstProtoType(fn.Results,messageNames)
					exact:=make([]Symbol,0,1)
					for _,rpc:=range candidates {
						if req!="" && resp!="" && protoLeaf(protoMeta(rpc.Metadata,"request_type"))==req && protoLeaf(protoMeta(rpc.Metadata,"response_type"))==resp {
							exact=append(exact,rpc)
						}
					}
					line:=fset.Position(field.Pos()).Line
					kind:="GRPC_"+role+"_METHOD"
					key:="grpc:"+source.Path+":"+kind+":"+ts.Name.Name+"."+method+":"+strconv.Itoa(line)
					signature:="grpc "+service+"."+method
					if req!="" || resp!="" { signature+="("+req+")->("+resp+")" }
					result.Symbols=append(result.Symbols,Symbol{
						Key:key,FilePath:source.Path,Kind:kind,Name:method,QualifiedName:service+"."+method,
						Language:"GO",LineStart:line,LineEnd:line,Signature:signature,
						Metadata:map[string]any{"service_name":service,"rpc_method":method,"request_type":req,"response_type":resp,"interface_name":ts.Name.Name,"generated_file":true},
					})
					resolution,targetKey:="UNRESOLVED",""
					if len(exact)==1 { resolution="RESOLVED";targetKey=exact[0].Key } else if len(exact)>1 || (len(exact)==0 && len(candidates)>1) { resolution="AMBIGUOUS" }
					result.Edges=append(result.Edges,Edge{
						SourceKey:key,TargetKey:targetKey,RelationType:"DECLARES_GRPC_"+role+"_RPC",
						TargetRef:service+"."+method,Resolution:resolution,LineNumber:line,
						Metadata:map[string]any{"basis":"generated_interface_signature","request_type":req,"response_type":resp},
					})
				}
			}
		}
	}
}

func firstProtoType(fields *ast.FieldList, known map[string]bool) string {
	if fields == nil {
		return ""
	}
	for _, field := range fields.List {
		// The context.Context parameter is transport metadata, not a proto message.
		if selector, ok := field.Type.(*ast.SelectorExpr); ok {
			if pkg, ok := selector.X.(*ast.Ident); ok && pkg.Name == "context" && selector.Sel.Name == "Context" {
				continue
			}
		}
		leaves := make(map[string]bool)
		collectTypeLeaves(field.Type, leaves, 0)
		candidates := make([]string, 0, len(leaves))
		for name := range leaves {
			if known[name] {
				candidates = append(candidates, name)
			}
		}
		sort.Strings(candidates)
		if len(candidates) > 0 {
			return candidates[0]
		}
	}
	return ""
}

func collectTypeLeaves(expr ast.Expr,out map[string]bool,depth int) {
	if expr==nil || depth>12 { return }
	switch v:=expr.(type) {
	case *ast.Ident: out[v.Name]=true
	case *ast.SelectorExpr: out[v.Sel.Name]=true
	case *ast.StarExpr: collectTypeLeaves(v.X,out,depth+1)
	case *ast.Ellipsis: collectTypeLeaves(v.Elt,out,depth+1)
	case *ast.ParenExpr: collectTypeLeaves(v.X,out,depth+1)
	case *ast.IndexExpr: collectTypeLeaves(v.X,out,depth+1);collectTypeLeaves(v.Index,out,depth+1)
	case *ast.IndexListExpr:
		collectTypeLeaves(v.X,out,depth+1)
		for _,idx:=range v.Indices { collectTypeLeaves(idx,out,depth+1) }
	case *ast.ArrayType: collectTypeLeaves(v.Elt,out,depth+1)
	}
}
