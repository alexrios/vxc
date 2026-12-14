package rules

import (
	"go/ast"
	"go/types"

	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/core"
	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/issue"
)

type ssrf struct {
	callListRule
}

func (r *ssrf) ResolveVar(n *ast.CallExpr, c *core.Context) bool {
	if len(n.Args) > 0 {
		arg := n.Args[0]
		if ident, ok := arg.(*ast.Ident); ok {
			obj := c.Info.ObjectOf(ident)
			if _, ok := obj.(*types.Var); ok {
				scope := c.Pkg.Scope()
				if scope != nil && scope.Lookup(ident.Name) != nil {

					return true
				}
				if !core.TryResolve(ident, c) {
					return true
				}
			}
		}
	}
	return false
}

func (r *ssrf) Match(n ast.Node, c *core.Context) (*issue.Issue, error) {

	if node := r.calls.ContainsPkgCallExpr(n, c, false); node != nil {
		if r.ResolveVar(node, c) {
			return c.NewIssue(n, r.ID(), r.What, r.Severity, r.Confidence), nil
		}
	}
	return nil, core.ErrNoIssue
}

func newSSRFCheck(id string, _ core.Config) (core.Rule, []ast.Node) {
	rule := &ssrf{newCallListRule(id, "Potential HTTP request made with variable url", issue.Medium, issue.Medium)}
	rule.AddAll("net/http", "Do", "Get", "Head", "Post", "PostForm", "RoundTrip")
	return rule, []ast.Node{(*ast.CallExpr)(nil)}
}
