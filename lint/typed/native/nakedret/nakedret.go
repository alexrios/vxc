// Package nakedret is the nakedret analyzer of github.com/alexkohler/nakedret v2.0.6, owned by vxc: it reports naked
// returns in functions longer than max-func-lines, with a suggested fix that names the returned values.
package nakedret

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/printer"
	"go/token"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"

	"github.com/versatile-sh/vxc/lint/typedapi"
)

const defaultMaxFuncLines uint = 30

// Analyzer reports the naked returns of functions longer than 30 lines, golangci-lint's default.
var Analyzer = newAnalyzer(defaultMaxFuncLines)

// Configure builds the analyzer from a linters.settings.nakedret entry.
func Configure(m map[string]any) (*analysis.Analyzer, error) {
	s, err := typedapi.DecodeSettings[typedapi.NakedretSettings]("nakedret", m)
	if err != nil {
		return nil, err
	}
	limit := defaultMaxFuncLines
	if s.MaxFuncLines != nil {
		limit = *s.MaxFuncLines
	}
	return newAnalyzer(limit), nil
}

func newAnalyzer(maxLength uint) *analysis.Analyzer {
	return &analysis.Analyzer{
		Name:     "nakedret",
		Doc:      "Checks that functions with naked returns are not longer than a maximum size (can be zero).",
		Requires: []*analysis.Analyzer{inspect.Analyzer},
		Run: func(pass *analysis.Pass) (any, error) {
			insp := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)
			visitor := &returnsVisitor{pass: pass, f: pass.Fset, maxLength: maxLength}
			insp.Nodes([]ast.Node{
				(*ast.FuncDecl)(nil),
				(*ast.FuncLit)(nil),
				(*ast.ReturnStmt)(nil),
			}, visitor.nodesVisit)
			return nil, nil
		},
	}
}

type returnsVisitor struct {
	pass      *analysis.Pass
	f         *token.FileSet
	maxLength uint
	functions []funcInfo
}

type funcInfo struct {
	funcType    *ast.FuncType
	funcName    string
	funcLength  int
	reportNaked bool
}

func hasNamedReturns(funcType *ast.FuncType) bool {
	if funcType == nil || funcType.Results == nil {
		return false
	}
	for _, field := range funcType.Results.List {
		for _, ident := range field.Names {
			if ident != nil {
				return true
			}
		}
	}
	return false
}

func nestedFuncName(functions []funcInfo) string {
	var names []string
	for _, f := range functions {
		names = append(names, f.funcName)
	}
	return strings.Join(names, ".")
}

func nakedReturnFix(s *ast.ReturnStmt, funcType *ast.FuncType) *ast.ReturnStmt {
	var nameExprs []ast.Expr
	for _, result := range funcType.Results.List {
		for _, ident := range result.Names {
			if ident != nil {
				nameExprs = append(nameExprs, ident)
			}
		}
	}
	sFix := *s
	sFix.Results = nameExprs
	return &sFix
}

func (v *returnsVisitor) nodesVisit(node ast.Node, push bool) bool {
	var (
		funcType *ast.FuncType
		funcName string
	)
	switch s := node.(type) {
	case *ast.FuncDecl:
		funcType = s.Type
		funcName = s.Name.Name
	case *ast.FuncLit:
		funcType = s.Type
		file := v.f.File(s.Pos())
		funcName = fmt.Sprintf("<func():%v>", file.Position(s.Pos()).Line)
	case *ast.ReturnStmt:
		fun := v.functions[len(v.functions)-1]
		funName := nestedFuncName(v.functions)
		if fun.reportNaked && len(s.Results) == 0 && push {
			d := analysis.Diagnostic{
				Pos:     s.Pos(),
				End:     s.End(),
				Message: fmt.Sprintf("naked return in func `%s` with %d lines of code", funName, fun.funcLength),
			}
			b := &bytes.Buffer{}
			if err := printer.Fprint(b, v.f, nakedReturnFix(s, fun.funcType)); err == nil {
				d.SuggestedFixes = []analysis.SuggestedFix{{
					Message: "explicit return statement",
					TextEdits: []analysis.TextEdit{{
						Pos:     s.Pos(),
						End:     s.End(),
						NewText: b.Bytes(),
					}},
				}}
			}
			v.pass.Report(d)
		}
	}
	if !push {
		if funcType == nil {
			return false
		}
		v.functions = v.functions[:len(v.functions)-1]
		return false
	}
	if push && funcType != nil {
		file := v.f.File(node.Pos())
		length := file.Position(node.End()).Line - file.Position(node.Pos()).Line
		if length == 0 {
			length = 1
		}
		v.functions = append(v.functions, funcInfo{
			funcType:    funcType,
			funcName:    funcName,
			funcLength:  length,
			reportNaked: uint(length) > v.maxLength && hasNamedReturns(funcType),
		})
	}
	return true
}
