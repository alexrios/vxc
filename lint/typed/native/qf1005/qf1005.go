// Package qf1005 is staticcheck's QF1005: math.Pow with a small integer exponent, which multiplication says directly.
package qf1005

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"

	"github.com/versatile-sh/vxc/lint/typed/internal/checkexpr"
	"github.com/versatile-sh/vxc/lint/typed/native/internal/check"
)

// Analyzer reports math.Pow(x, n) for an integer literal n from 0 to 3 and an x without side effects, with the fix
// that expands the call into multiplications.
var Analyzer = &analysis.Analyzer{
	Name:     "QF1005",
	Doc:      "Expand call to math.Pow",
	URL:      "https://staticcheck.dev/docs/checks/#QF1005",
	Requires: []*analysis.Analyzer{inspect.Analyzer},
	Run:      run,
}

var pow = check.NewSymbols("math.Pow")

func conversion(pass *analysis.Pass, x ast.Expr) (bool, bool) {
	if t, ok := pass.TypesInfo.Types[x]; !ok || t.Value == nil {
		return false, true
	}
	info := types.Info{Types: map[ast.Expr]types.TypeAndValue{}}
	if err := checkexpr.Check(pass.Fset, pass.Pkg, x.Pos(), x, &info); err != nil {
		return false, false
	}
	if t, ok := info.Types[x].Type.(*types.Basic); ok {
		return t.Kind() != types.UntypedFloat && t.Kind() != types.Float64, true
	}
	return true, true
}

func expansion(x ast.Expr, n int64) (ast.Expr, bool) {
	switch n {
	case 0:
		return &ast.BasicLit{Kind: token.FLOAT, Value: "1.0"}, true
	case 1:
		return x, true
	case 2, 3:
		r := &ast.BinaryExpr{X: x, Op: token.MUL, Y: x}
		for i := 3; i <= int(n); i++ {
			r = &ast.BinaryExpr{X: r, Op: token.MUL, Y: x}
		}
		rc, ok := check.CopyExpr(r)
		if !ok {
			return nil, false
		}
		return check.SimplifyParentheses(rc), true
	}
	return nil, false
}

func run(pass *analysis.Pass) (any, error) {
	if check.Rejects(!check.Imports(pass.Pkg, "math")) || !check.Visible(pass, "math") {
		return nil, nil
	}
	info := pass.TypesInfo
	r := check.NewReporter(pass)
	pass.ResultOf[inspect.Analyzer].(*inspector.Inspector).Preorder([]ast.Node{(*ast.CallExpr)(nil)}, func(n ast.Node) {
		call := n.(*ast.CallExpr)
		if len(call.Args) != 2 || pow.Of(info, call.Fun) == "" {
			return
		}
		value, ok := check.IntegerLiteral(info, call.Args[1])
		if !ok {
			return
		}
		x := ast.Unparen(call.Args[0])
		if check.MayHaveSideEffects(x) {
			return
		}
		exp, ok := constant.Int64Val(constant.ToInt(value))
		if !ok {
			return
		}
		convert, ok := conversion(pass, x)
		if !ok {
			return
		}
		replacement, ok := expansion(x, exp)
		if !ok {
			return
		}
		if convert && exp != 0 {
			replacement = &ast.CallExpr{Fun: &ast.Ident{Name: "float64"}, Args: []ast.Expr{replacement}}
		}
		r.Report(call, "could expand call to math.Pow",
			analysis.SuggestedFix{Message: "Expand call to math.Pow", TextEdits: []analysis.TextEdit{{Pos: call.Pos(), End: call.End(), NewText: []byte(check.Render(pass.Fset, replacement))}}})
	})
	return nil, nil
}
