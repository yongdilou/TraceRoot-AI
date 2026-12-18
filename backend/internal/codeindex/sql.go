package codeindex

import (
	"crypto/sha256"
	"encoding/hex"
	"go/ast"
	"go/token"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var (
	sqlVerbPattern = regexp.MustCompile("(?is)^\\s*(?:(?:--[^\\n]*(?:\\n|$))|(?:/\\*.*?\\*/\\s*))*?(SELECT|INSERT|UPDATE|DELETE|WITH|MERGE|REPLACE|CREATE|ALTER|DROP|TRUNCATE|CALL|EXPLAIN)\\b")
	sqlTablePattern = regexp.MustCompile("(?i)\\b(?:FROM|JOIN|UPDATE|INTO|TABLE)\\s+(?:\\x60|\\\")?([a-z_][a-z0-9_$]*(?:\\.[a-z_][a-z0-9_$]*)?)(?:\\x60|\\\")?")
)

type sqlQuerySummary struct {
	verb       string
	accessKind string
	tables     []string
}

func extractGoSQLOperations(filePath string, fset *token.FileSet, file *ast.File, function *ast.FuncDecl, functionKey string) ([]Symbol, []pendingEdge) {
	if file == nil || function == nil || function.Body == nil {
		return nil, nil
	}
	constants := collectStringConstants(file)
	symbols := make([]Symbol, 0)
	edges := make([]pendingEdge, 0)
	receiver := ""
	if function.Recv != nil && len(function.Recv.List) > 0 {
		receiver = exprName(function.Recv.List[0].Type)
	}
	functionName := function.Name.Name
	if receiver != "" {
		functionName = receiver + "." + functionName
	}

	ast.Inspect(function.Body, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		selector, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		argIndex, supported := sqlArgumentIndex(selector.Sel.Name)
		if !supported || argIndex >= len(call.Args) {
			return true
		}
		statement, resolved := evalStaticString(call.Args[argIndex], constants, make(map[string]bool), 0)
		if !resolved || len(statement) == 0 || len(statement) > 64*1024 {
			return true
		}
		summary, valid := summarizeSQL(statement)
		if !valid {
			return true
		}
		start := fset.Position(call.Pos()).Line
		end := fset.Position(call.End()).Line
		digest := sha256.Sum256([]byte(statement))
		hash := hex.EncodeToString(digest[:])
		key := "sql:" + filePath + ":" + functionName + ":" + strconv.Itoa(start) + ":" + hash[:12]
		tableLabel := strings.Join(summary.tables, ",")
		name := summary.verb
		qualified := functionName + ".SQL." + summary.verb
		signature := "SQL " + summary.verb
		if tableLabel != "" {
			qualified += "." + tableLabel
			signature += " · " + tableLabel
		}
		symbols = append(symbols, Symbol{
			Key: key, FilePath: filePath, Kind: "SQL_OPERATION", Name: name,
			QualifiedName: qualified, Language: "GO", LineStart: start, LineEnd: end,
			Signature: signature,
			Metadata: map[string]any{
				"sql_verb": summary.verb,
				"access_kind": summary.accessKind,
				"tables": summary.tables,
				"statement_sha256": hash,
				"query_method": selector.Sel.Name,
				"receiver": exprName(selector.X),
				"statement_storage": "hash_and_summary_only",
			},
		})
		targetRef := summary.verb
		if tableLabel != "" {
			targetRef += " " + tableLabel
		}
		edges = append(edges, pendingEdge{edge: Edge{
			SourceKey: functionKey, TargetKey: key, RelationType: "EXECUTES_SQL",
			TargetRef: targetRef, Resolution: "RESOLVED", LineNumber: start,
			Metadata: map[string]any{
				"basis": "static_sql_string",
				"statement_sha256": hash,
				"access_kind": summary.accessKind,
			},
		}})
		return true
	})
	return symbols, edges
}

func sqlArgumentIndex(method string) (int, bool) {
	switch method {
	case "ExecContext", "QueryContext", "QueryRowContext", "SelectContext", "NamedExecContext", "NamedQueryContext", "PrepareContext":
		return 1, true
	case "Exec", "Query", "QueryRow", "Select", "NamedExec", "NamedQuery", "MustExec", "Prepare", "Raw":
		return 0, true
	default:
		return 0, false
	}
}

func collectStringConstants(file *ast.File) map[string]ast.Expr {
	constants := make(map[string]ast.Expr)
	if file == nil {
		return constants
	}
	for _, declaration := range file.Decls {
		general, ok := declaration.(*ast.GenDecl)
		if !ok || general.Tok != token.CONST {
			continue
		}
		for _, spec := range general.Specs {
			values, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for index, name := range values.Names {
				if index < len(values.Values) {
					constants[name.Name] = values.Values[index]
				}
			}
		}
	}
	return constants
}

func evalStaticString(expression ast.Expr, constants map[string]ast.Expr, visiting map[string]bool, depth int) (string, bool) {
	if expression == nil || depth > 8 {
		return "", false
	}
	switch value := expression.(type) {
	case *ast.BasicLit:
		if value.Kind != token.STRING {
			return "", false
		}
		text, err := strconv.Unquote(value.Value)
		return text, err == nil
	case *ast.Ident:
		constant, ok := constants[value.Name]
		if !ok || visiting[value.Name] {
			return "", false
		}
		visiting[value.Name] = true
		text, valid := evalStaticString(constant, constants, visiting, depth+1)
		delete(visiting, value.Name)
		return text, valid
	case *ast.BinaryExpr:
		if value.Op != token.ADD {
			return "", false
		}
		left, leftOK := evalStaticString(value.X, constants, visiting, depth+1)
		right, rightOK := evalStaticString(value.Y, constants, visiting, depth+1)
		if !leftOK || !rightOK || len(left)+len(right) > 64*1024 {
			return "", false
		}
		return left + right, true
	case *ast.ParenExpr:
		return evalStaticString(value.X, constants, visiting, depth+1)
	default:
		return "", false
	}
}

func summarizeSQL(statement string) (sqlQuerySummary, bool) {
	match := sqlVerbPattern.FindStringSubmatch(strings.TrimSpace(statement))
	if len(match) != 2 {
		return sqlQuerySummary{}, false
	}
	verb := strings.ToUpper(match[1])
	accessKind := "UNKNOWN"
	switch verb {
	case "SELECT", "EXPLAIN":
		accessKind = "READ"
	case "INSERT", "UPDATE", "DELETE", "MERGE", "REPLACE", "TRUNCATE":
		accessKind = "WRITE"
	case "CREATE", "ALTER", "DROP":
		accessKind = "DDL"
	}
	tableSet := make(map[string]bool)
	for _, tableMatch := range sqlTablePattern.FindAllStringSubmatch(statement, -1) {
		if len(tableMatch) < 2 {
			continue
		}
		table := strings.ToLower(strings.TrimSpace(tableMatch[1]))
		if table != "" {
			tableSet[table] = true
		}
	}
	tables := make([]string, 0, len(tableSet))
	for table := range tableSet {
		tables = append(tables, table)
	}
	sort.Strings(tables)
	if len(tables) > 16 {
		tables = tables[:16]
	}
	return sqlQuerySummary{verb: verb, accessKind: accessKind, tables: tables}, true
}
