// Package opaque is the opaque analyzer of github.com/uudashr/iface v1.5.3, owned by vxc: it reports functions that return an interface where a concrete type is always returned.
package opaque

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"github.com/versatile-sh/vxc/lint/typed/native/iface/internal/directive"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

// New returns the opaque analyzer, reporting functions that return an interface but only ever return one concrete type.
func New() *analysis.Analyzer {
	r := runner{}

	analyzer := &analysis.Analyzer{
		Name:     "opaque",
		Doc:      "Detects functions that return an interface type, but only ever return a single concrete implementation.",
		Requires: []*analysis.Analyzer{inspect.Analyzer},
		Run:      r.run,
	}

	return analyzer
}

type runner struct {
}

func (r *runner) run(pass *analysis.Pass) (any, error) {
	inspect := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)

	nodeFilter := []ast.Node{
		(*ast.FuncDecl)(nil),
	}

	inspect.Preorder(nodeFilter, func(n ast.Node) {
		funcDecl := n.(*ast.FuncDecl)

		if funcDecl.Recv != nil {

			return
		}

		if funcDecl.Body == nil {

			return
		}

		if funcDecl.Type.Results == nil {

			return
		}

		if directive.ShouldIgnore(funcDecl.Doc, pass.Analyzer.Name) {
			return
		}

		var (
			hasInterfaceReturnType bool
			outCount               int
		)

		namedReturnObjs := make(map[*types.Var]int)
		{
			idx := 0

			for _, result := range funcDecl.Type.Results.List {

				for _, name := range result.Names {
					if obj := pass.TypesInfo.Defs[name]; obj != nil {

						if v, ok := obj.(*types.Var); ok {
							namedReturnObjs[v] = idx
						}
					}

					idx++
				}

				if len(result.Names) == 0 {
					idx++
				}

				outCount += max(1, len(result.Names))

				if !hasInterfaceReturnType {
					typ := pass.TypesInfo.TypeOf(result.Type)
					hasInterfaceReturnType = typ != nil && types.IsInterface(typ)
				}
			}
		}

		if !hasInterfaceReturnType {

			return
		}

		retStmtTypes := make([]map[types.Type]struct{}, outCount)
		for i := range retStmtTypes {
			retStmtTypes[i] = make(map[types.Type]struct{})
		}

		ast.Inspect(funcDecl.Body, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.FuncLit:

				return false
			case *ast.AssignStmt:
				if n.Tok != token.ASSIGN {
					return true
				}

				for i, lhs := range n.Lhs {

					ident, ok := lhs.(*ast.Ident)
					if !ok {
						continue
					}

					obj := pass.TypesInfo.Uses[ident]

					if obj == nil {
						continue
					}

					v, ok := obj.(*types.Var)

					if !ok {
						continue
					}

					pos, found := namedReturnObjs[v]

					if !found {
						continue
					}

					var typ types.Type

					switch {
					case len(n.Rhs) == 1:
						typ = pass.TypesInfo.TypeOf(n.Rhs[0])
						if tuple, ok := typ.(*types.Tuple); ok {
							if i < tuple.Len() {
								typ = tuple.At(i).Type()
							} else {
								typ = nil
							}
						}

					case i < len(n.Rhs):
						typ = pass.TypesInfo.TypeOf(n.Rhs[i])

					default:
						typ = nil

					}

					if typ != nil && !isUntypedNil(typ) {
						retStmtTypes[pos][typ] = struct{}{}
					}
				}

				return true
			case *ast.ReturnStmt:

				for i, result := range n.Results {

					switch res := result.(type) {
					case *ast.CallExpr:

						typ := pass.TypesInfo.TypeOf(res)
						switch typ := typ.(type) {
						case *types.Tuple:
							for j := range typ.Len() {
								v := typ.At(j)
								vTyp := v.Type()
								retStmtTypes[j][vTyp] = struct{}{}

							}
						default:
							retStmtTypes[i][typ] = struct{}{}
						}

					case *ast.Ident:

						if obj := pass.TypesInfo.Uses[res]; obj != nil {
							if v, ok := obj.(*types.Var); ok {
								if _, found := namedReturnObjs[v]; found {
									break
								}
							}
						}

						typ := pass.TypesInfo.TypeOf(res)
						isNilStmt := isUntypedNil(typ)

						if !isNilStmt {
							retStmtTypes[i][typ] = struct{}{}
						}
					default:

						typ := pass.TypesInfo.TypeOf(res)
						retStmtTypes[i][typ] = struct{}{}
					}
				}

				return false
			default:
				return true
			}
		})

		var nextIdx int

		for _, result := range funcDecl.Type.Results.List {
			resType := result.Type
			typ := pass.TypesInfo.TypeOf(resType)

			consumeCount := 1
			if len(result.Names) > 0 {
				consumeCount = len(result.Names)
			}

			currentIdx := nextIdx
			nextIdx += consumeCount

			if !types.IsInterface(typ) {

				continue
			}

			errorType := types.Universe.Lookup("error").Type()
			anyType := types.Universe.Lookup("any").Type()

			if types.Identical(typ, errorType) || types.Identical(typ, anyType) {
				continue
			}

			if !fromSamePackage(pass, typ) {

				continue
			}

			stmtTyps := retStmtTypes[currentIdx]

			stmtTypsSize := len(stmtTyps)
			if stmtTypsSize > 1 {

				continue
			}

			if stmtTypsSize == 0 {

				continue
			}

			var stmtTyp types.Type
			for t := range stmtTyps {

				stmtTyp = t
			}

			if types.IsInterface(stmtTyp) {

				continue
			}

			switch stmtTyp := stmtTyp.(type) {
			case *types.Basic:
				if stmtTyp.Kind() == types.UntypedNil {

					continue
				}
			case *types.Named:
				if _, ok := stmtTyp.Underlying().(*types.Signature); ok {

					continue
				}
			}

			retTypeName := typ.String()
			if fromSamePackage(pass, typ) {
				retTypeName = removePkgPrefix(retTypeName)
			}

			stmtTypName := stmtTyp.String()
			if fromSamePackage(pass, stmtTyp) {
				stmtTypName = removePkgPrefix(stmtTypName)
			}

			msg := fmt.Sprintf("'%s' function return '%s' interface at the %s result, abstract a single concrete implementation of '%s'",
				funcDecl.Name.Name,
				retTypeName,
				positionStr(currentIdx),
				stmtTypName)

			pass.Report(analysis.Diagnostic{
				Pos:     result.Type.Pos(),
				Message: msg,
				SuggestedFixes: []analysis.SuggestedFix{
					{
						Message: "Replace the interface return type with the concrete type",
						TextEdits: []analysis.TextEdit{
							{
								Pos:     result.Type.Pos(),
								End:     result.Type.End(),
								NewText: []byte(stmtTypName),
							},
						},
					},
				},
			})
		}
	})

	return nil, nil
}

func isUntypedNil(typ types.Type) bool {
	if b, ok := typ.(*types.Basic); ok {
		return b.Kind() == types.UntypedNil
	}

	return false
}

func positionStr(idx int) string {
	switch idx {
	case 0:
		return "1st"
	case 1:
		return "2nd"
	case 2:
		return "3rd"
	default:
		return fmt.Sprintf("%dth", idx+1)
	}
}

func fromSamePackage(pass *analysis.Pass, typ types.Type) bool {
	switch typ := typ.(type) {
	case *types.Named:
		currentPkg := pass.Pkg
		ifacePkg := typ.Obj().Pkg()

		return currentPkg == ifacePkg
	case *types.Pointer:
		return fromSamePackage(pass, typ.Elem())
	default:
		return false
	}
}

func removePkgPrefix(typeStr string) string {
	if len(typeStr) == 0 {
		return typeStr
	}

	if typeStr[0] == '*' {
		return "*" + removePkgPrefix(typeStr[1:])
	}

	if lastDot := strings.LastIndex(typeStr, "."); lastDot != -1 {
		return typeStr[lastDot+1:]
	}

	return typeStr
}
