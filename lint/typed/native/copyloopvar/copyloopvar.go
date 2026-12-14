// Package copyloopvar is the copyloopvar analyzer of github.com/karamaru-alpha/copyloopvar v1.2.2: a copy of a loop
// variable made in the body of its loop is reported, and check-alias widens it to any assignment of the variable.
package copyloopvar

import (
	"fmt"
	"go/ast"
	"go/token"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"

	"github.com/versatile-sh/vxc/lint/typedapi"
)

// Analyzer is copyloopvar with check-alias off.
var Analyzer = New(false)

// New returns the analyzer, with check-alias set to checkAlias.
func New(checkAlias bool) *analysis.Analyzer {
	return &analysis.Analyzer{
		Name: "copyloopvar",
		Doc:  "a linter detects places where loop variables are copied",
		Run: func(pass *analysis.Pass) (any, error) {
			return run(pass, checkAlias)
		},
		Requires: []*analysis.Analyzer{inspect.Analyzer},
	}
}

// Configure builds the analyzer from a linters.settings.copyloopvar entry.
func Configure(m map[string]any) (*analysis.Analyzer, error) {
	s, err := typedapi.DecodeSettings[typedapi.CopyloopvarSettings]("copyloopvar", m)
	if err != nil {
		return nil, err
	}
	return New(s.CheckAlias), nil
}

func run(pass *analysis.Pass, checkAlias bool) (any, error) {
	pass.ResultOf[inspect.Analyzer].(*inspector.Inspector).Preorder([]ast.Node{
		(*ast.RangeStmt)(nil),
		(*ast.ForStmt)(nil),
	}, func(n ast.Node) {
		switch node := n.(type) {
		case *ast.RangeStmt:
			checkRangeStmt(pass, node, checkAlias)
		case *ast.ForStmt:
			checkForStmt(pass, node, checkAlias)
		}
	})
	return nil, nil
}

func checkRangeStmt(pass *analysis.Pass, rangeStmt *ast.RangeStmt, checkAlias bool) {
	key, ok := rangeStmt.Key.(*ast.Ident)
	if !ok {
		return
	}
	var value *ast.Ident
	if rangeStmt.Value != nil {
		if value, ok = rangeStmt.Value.(*ast.Ident); !ok {
			return
		}
	}
	for _, stmt := range rangeStmt.Body.List {
		assignStmt, ok := stmt.(*ast.AssignStmt)
		if !ok || assignStmt.Tok != token.DEFINE {
			continue
		}
		for i, rh := range assignStmt.Rhs {
			right, ok := rh.(*ast.Ident)
			if !ok {
				continue
			}
			if right.Name != key.Name && (value == nil || right.Name != value.Name) {
				continue
			}
			if !checkAlias && !sameName(assignStmt, i, right) {
				continue
			}
			report(pass, assignStmt, right, i)
		}
	}
}

func checkForStmt(pass *analysis.Pass, forStmt *ast.ForStmt, checkAlias bool) {
	if forStmt.Init == nil {
		return
	}
	initAssignStmt, ok := forStmt.Init.(*ast.AssignStmt)
	if !ok {
		return
	}
	initVarNameMap := make(map[string]any, len(initAssignStmt.Lhs))
	for _, lh := range initAssignStmt.Lhs {
		if initVar, ok := lh.(*ast.Ident); ok {
			initVarNameMap[initVar.Name] = struct{}{}
		}
	}
	for _, stmt := range forStmt.Body.List {
		assignStmt, ok := stmt.(*ast.AssignStmt)
		if !ok || assignStmt.Tok != token.DEFINE {
			continue
		}
		for i, rh := range assignStmt.Rhs {
			right, ok := rh.(*ast.Ident)
			if !ok {
				continue
			}
			if _, ok := initVarNameMap[right.Name]; !ok {
				continue
			}
			if !checkAlias && !sameName(assignStmt, i, right) {
				continue
			}
			report(pass, assignStmt, right, i)
		}
	}
}

func sameName(assignStmt *ast.AssignStmt, i int, right *ast.Ident) bool {
	left, ok := assignStmt.Lhs[i].(*ast.Ident)
	return ok && left.Name == right.Name
}

func report(pass *analysis.Pass, assignStmt *ast.AssignStmt, right *ast.Ident, i int) {
	diagnostic := analysis.Diagnostic{
		Pos:     assignStmt.Pos(),
		Message: fmt.Sprintf(`The copy of the 'for' variable "%s" can be deleted (Go 1.22+)`, right.Name),
	}
	if i == 0 && isSimpleAssignStmt(assignStmt, right) {
		diagnostic.SuggestedFixes = append(diagnostic.SuggestedFixes, analysis.SuggestedFix{
			TextEdits: []analysis.TextEdit{{
				Pos:     assignStmt.Pos(),
				End:     assignStmt.End(),
				NewText: nil,
			}},
		})
	}
	pass.Report(diagnostic)
}

func isSimpleAssignStmt(assignStmt *ast.AssignStmt, rhs *ast.Ident) bool {
	if len(assignStmt.Lhs) != 1 {
		return false
	}
	lhs, ok := assignStmt.Lhs[0].(*ast.Ident)
	return ok && rhs.Name == lhs.Name
}
