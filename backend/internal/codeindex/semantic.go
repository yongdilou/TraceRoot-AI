package codeindex

import (
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"path"
	"sort"
	"strconv"
	"strings"
)

type checkedGoPackage struct {
	packageKey string
	objects    map[token.Pos]string
}

type packageGroup struct {
	importPath string
	packageKey string
	fset       *token.FileSet
	files      []*ast.File
	deps       map[string]bool
	parseErr   error
}

type localImporter struct {
	modulePath string
	packages   map[string]*types.Package
	fallback   types.Importer
}

func (i *localImporter) Import(importPath string) (*types.Package, error) {
	if pkg, ok := i.packages[importPath]; ok {
		return pkg, nil
	}
	if i.modulePath != "" && (importPath == i.modulePath || strings.HasPrefix(importPath, i.modulePath+"/")) {
		return nil, fmt.Errorf("local package %q is not available in this source snapshot", importPath)
	}
	return i.fallback.Import(importPath)
}

// ParseModulePath reads only the module directive from a go.mod file.
// It does not evaluate replace directives or execute module tooling.
func ParseModulePath(goMod []byte) string {
	for _, line := range strings.Split(string(goMod), "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) == 2 && fields[0] == "module" {
			return strings.Trim(fields[1], "\"")
		}
	}
	return ""
}

// AnalyzeWithModule performs the conservative syntax pass and then attempts
// Go type checking for complete, locally available packages in the module.
func AnalyzeWithModule(files []SourceFile, modulePath string) Result {
	result := Analyze(files)
	modulePath = strings.TrimSpace(modulePath)
	if modulePath == "" {
		return result
	}
	checked, warnings := resolveGoCallsWithTypes(files, modulePath, &result)
	result.TypeCheckedPackages = checked
	if len(warnings) > 0 {
		result.Partial = true
		result.Warnings = append(result.Warnings, warnings...)
		if len(result.Warnings) > 50 {
			result.Warnings = result.Warnings[:50]
		}
	}
	return result
}

func resolveGoCallsWithTypes(files []SourceFile, modulePath string, result *Result) (int, []string) {
	groups := make(map[string]*packageGroup)
	warnings := make([]string, 0)

	for _, source := range files {
		if !strings.EqualFold(path.Ext(source.Path), ".go") || strings.HasSuffix(source.Path, "_test.go") {
			continue
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, source.Path, source.Content, parser.ParseComments|parser.AllErrors)
		if file == nil {
			warnings = append(warnings, source.Path+": Go type checking skipped because parsing failed")
			continue
		}
		dir := path.Dir(source.Path)
		importPath := modulePath
		if dir != "." && dir != "" {
			importPath += "/" + strings.TrimPrefix(dir, "./")
		}
		key := importPath + "|" + file.Name.Name
		group := groups[key]
		if group == nil {
			group = &packageGroup{
				importPath: importPath,
				packageKey: "package:" + source.Path + ":" + file.Name.Name,
				fset: token.NewFileSet(),
				deps: make(map[string]bool),
			}
			groups[key] = group
		}
		if err != nil {
			group.parseErr = err
		}
		// Reparse using the group's shared FileSet. Object positions from a
		// package are meaningful only in the FileSet used by its type checker.
		sharedFile, sharedErr := parser.ParseFile(group.fset, source.Path, source.Content, parser.ParseComments|parser.AllErrors)
		if sharedFile == nil {
			group.parseErr = sharedErr
			continue
		}
		if sharedErr != nil {
			group.parseErr = sharedErr
		}
		group.files = append(group.files, sharedFile)
		for _, imported := range sharedFile.Imports {
			importPath, unquoteErr := strconv.Unquote(imported.Path.Value)
			if unquoteErr == nil && (importPath == modulePath || strings.HasPrefix(importPath, modulePath+"/")) {
				group.deps[importPath] = true
			}
		}
	}

	byImportPath := make(map[string]string)
	for key, group := range groups {
		if existing, exists := byImportPath[group.importPath]; exists && existing != key {
			warnings = append(warnings, "multiple Go packages map to import path "+group.importPath+"; type checking skipped")
			byImportPath[group.importPath] = ""
		} else {
			byImportPath[group.importPath] = key
		}
	}

	importedPackages := make(map[string]*types.Package)
	checkedPackages := make(map[string]*checkedGoPackage)
	failed := make(map[string]bool)
	fallback := importer.Default()
	pending := make(map[string]*packageGroup)
	for key, group := range groups {
		pending[key] = group
	}
	checkedCount := 0

	for len(pending) > 0 {
		keys := make([]string, 0, len(pending))
		for key := range pending {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		progress := false

		for _, key := range keys {
			group := pending[key]
			if group.parseErr != nil {
				warnings = append(warnings, group.importPath+": Go type checking skipped because package has syntax errors")
				failed[key] = true
				delete(pending, key)
				progress = true
				continue
			}
			waiting := false
			missingLocal := false
			for dep := range group.deps {
				depKey, exists := byImportPath[dep]
				if !exists || depKey == "" {
					missingLocal = true
					break
				}
				if _, ok := importedPackages[dep]; !ok {
					if failed[depKey] {
						missingLocal = true
						break
					}
					waiting = true
					break
				}
			}
			if waiting {
				continue
			}
			if missingLocal {
				warnings = append(warnings, group.importPath+": local dependency is missing or ambiguous in the bounded source snapshot")
				failed[key] = true
				delete(pending, key)
				progress = true
				continue
			}

			imp := &localImporter{modulePath: modulePath, packages: importedPackages, fallback: fallback}
			info := &types.Info{
				Defs: make(map[*ast.Ident]types.Object),
				Uses: make(map[*ast.Ident]types.Object),
				Selections: make(map[*ast.SelectorExpr]*types.Selection),
			}
			typeErrors := 0
			config := &types.Config{
				Importer: imp,
				Error: func(error) {
					typeErrors++
				},
			}
			checkedPkg, err := config.Check(group.importPath, group.fset, group.files, info)
			if err != nil || typeErrors > 0 || checkedPkg == nil {
				warnings = append(warnings, group.importPath+": Go type checking incomplete; unresolved relationships were retained")
				failed[key] = true
				delete(pending, key)
				progress = true
				continue
			}

			importedPackages[group.importPath] = checkedPkg
			objectKeys := make(map[token.Pos]string)
			for _, astFile := range group.files {
				for _, declaration := range astFile.Decls {
					fn, ok := declaration.(*ast.FuncDecl)
					if !ok {
						continue
					}
					start := group.fset.Position(fn.Pos()).Line
					kind := "FUNCTION"
					qualified := fn.Name.Name
					if fn.Recv != nil && len(fn.Recv.List) > 0 {
						kind = "METHOD"
						qualified = exprName(fn.Recv.List[0].Type) + "." + fn.Name.Name
					}
					filePath := group.fset.Position(fn.Pos()).Filename
					objectKeys[fn.Name.Pos()] = "go:" + filePath + ":" + kind + ":" + qualified + ":" + strconv.Itoa(start)
				}
			}
			checkedPackages[group.importPath] = &checkedGoPackage{
				packageKey: group.packageKey, objects: objectKeys,
			}
			checkedCount++
			delete(pending, key)
			progress = true

			for _, astFile := range group.files {
				for _, imported := range astFile.Imports {
					importPath, unquoteErr := strconv.Unquote(imported.Path.Value)
					if unquoteErr != nil {
						continue
					}
					targetPackage := checkedPackages[importPath]
					if targetPackage == nil || targetPackage.packageKey == "" {
						continue
					}
					line := group.fset.Position(imported.Pos()).Line
					sourcePath := group.fset.Position(imported.Pos()).Filename
					sourceKey := "file:" + sourcePath
					for edgeIndex := range result.Edges {
						edge := &result.Edges[edgeIndex]
						if edge.RelationType == "IMPORTS" && edge.SourceKey == sourceKey &&
							edge.LineNumber == line && edge.TargetRef == importPath {
							edge.TargetKey = targetPackage.packageKey
							edge.Resolution = "RESOLVED"
						}
					}
				}
				for _, declaration := range astFile.Decls {
					caller, ok := declaration.(*ast.FuncDecl)
					if !ok || caller.Body == nil {
						continue
					}
					callerLine := group.fset.Position(caller.Pos()).Line
					kind := "FUNCTION"
					qualified := caller.Name.Name
					if caller.Recv != nil && len(caller.Recv.List) > 0 {
						kind = "METHOD"
						qualified = exprName(caller.Recv.List[0].Type) + "." + caller.Name.Name
					}
					callerPath := group.fset.Position(caller.Pos()).Filename
					sourceKey := "go:" + callerPath + ":" + kind + ":" + qualified + ":" + strconv.Itoa(callerLine)
					ast.Inspect(caller.Body, func(node ast.Node) bool {
						call, ok := node.(*ast.CallExpr)
						if !ok {
							return true
						}
						line := group.fset.Position(call.Pos()).Line
						resolveLocalReference := func(relationType string, targetRef string, expression ast.Expr) {
							obj := referencedObject(expression, info)
							fn, ok := obj.(*types.Func)
							if !ok || fn.Pkg() == nil {
								return
							}
							targetPackage := checkedPackages[fn.Pkg().Path()]
							if targetPackage == nil {
								return
							}
							targetKey := targetPackage.objects[fn.Pos()]
							if targetKey == "" {
								return
							}
							for edgeIndex := range result.Edges {
								edge := &result.Edges[edgeIndex]
								if edge.RelationType == relationType && edge.SourceKey == sourceKey &&
									edge.LineNumber == line && edge.TargetRef == targetRef {
									edge.TargetKey = targetKey
									edge.Resolution = "RESOLVED"
								}
							}
						}
						resolveLocalReference("CALLS", exprName(call.Fun), call.Fun)
						if len(call.Args) > 1 {
							handlerRef := exprName(call.Args[1])
							if handlerRef != "" {
								resolveLocalReference("ROUTE_HANDLES", handlerRef, call.Args[1])
							}
						}
						return true
					})
				}
			}
		}
		if !progress {
			for key, group := range pending {
				warnings = append(warnings, group.importPath+": import cycle or unavailable local dependency prevented type checking")
				failed[key] = true
				delete(pending, key)
			}
		}
	}
	return checkedCount, warnings
}

func referencedObject(expression ast.Expr, info *types.Info) types.Object {
	switch value := expression.(type) {
	case *ast.Ident:
		return info.Uses[value]
	case *ast.SelectorExpr:
		if selection := info.Selections[value]; selection != nil {
			return selection.Obj()
		}
		return info.Uses[value.Sel]
	case *ast.IndexExpr:
		return referencedObject(value.X, info)
	case *ast.IndexListExpr:
		return referencedObject(value.X, info)
	case *ast.ParenExpr:
		return referencedObject(value.X, info)
	default:
		return nil
	}
}

func calledObject(call *ast.CallExpr, info *types.Info) types.Object {
	return referencedObject(call.Fun, info)
}
