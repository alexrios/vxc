// Package rules holds the AST rules of the gosec port.
package rules

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"

	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/core"
	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/issue"
)

type archive struct {
	callListRule
	argTypes []string
}

func getArchiveBaseType(expr ast.Expr, ctx *core.Context, file *ast.File) types.Type {
	switch e := expr.(type) {
	case *ast.SelectorExpr:
		return ctx.Info.TypeOf(e.X)
	case *ast.Ident:
		obj := ctx.Info.ObjectOf(e)
		if v, ok := obj.(*types.Var); ok && file != nil {
			var baseType types.Type
			ast.Inspect(file, func(n ast.Node) bool {
				if assign, ok := n.(*ast.AssignStmt); ok && assign.Tok == token.DEFINE {
					for i, lhs := range assign.Lhs {
						if id, ok := lhs.(*ast.Ident); ok &&
							id.Pos() == v.Pos() && ctx.Info.ObjectOf(id) == v {
							if i < len(assign.Rhs) {
								if sel, ok := assign.Rhs[i].(*ast.SelectorExpr); ok {
									baseType = ctx.Info.TypeOf(sel.X)
								}
							}
							return false
						}
					}
				}
				return true
			})
			return baseType
		}
	}
	return nil
}

func (a *archive) Match(n ast.Node, ctx *core.Context) (*issue.Issue, error) {
	if node := a.calls.ContainsPkgCallExpr(n, ctx, false); node != nil {

		file := core.ContainingFile(node, ctx)
		for _, arg := range node.Args {
			if baseType := getArchiveBaseType(arg, ctx, file); baseType != nil {
				if slices.Contains(a.argTypes, baseType.String()) {
					return ctx.NewIssue(n, a.ID(), a.What, a.Severity, a.Confidence), nil
				}
			}
		}
	}
	return nil, core.ErrNoIssue
}

func newArchive(id string, _ core.Config) (core.Rule, []ast.Node) {
	rule := &archive{
		callListRule: newCallListRule(id, "File traversal when extracting zip/tar archive", issue.Medium, issue.High),
		argTypes:     []string{"*archive/zip.File", "*archive/tar.Header"},
	}
	rule.Add("path/filepath", "Join").Add("path", "Join")
	return rule, []ast.Node{(*ast.CallExpr)(nil)}
}
