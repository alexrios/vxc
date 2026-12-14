package rules

import (
	"go/ast"
	"go/token"
	"go/types"

	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/core"
	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/issue"
)

type implicitAliasing struct {
	issue.MetaData
	aliases         map[*types.Var]struct{}
	rightBrace      token.Pos
	acceptableAlias []*ast.UnaryExpr
}

func containsUnary(exprs []*ast.UnaryExpr, expr *ast.UnaryExpr) bool {
	for _, e := range exprs {
		if e == expr {
			return true
		}
	}
	return false
}

func getIdentExpr(expr ast.Expr) (*ast.Ident, bool) {
	return doGetIdentExpr(expr, false)
}

func doGetIdentExpr(expr ast.Expr, hasSelector bool) (*ast.Ident, bool) {
	switch node := expr.(type) {
	case *ast.Ident:
		return node, hasSelector
	case *ast.SelectorExpr:
		return doGetIdentExpr(node.X, true)
	case *ast.UnaryExpr:
		return doGetIdentExpr(node.X, hasSelector)
	default:
		return nil, false
	}
}

func (r *implicitAliasing) Match(n ast.Node, c *core.Context) (*issue.Issue, error) {

	major, minor, _ := core.GoVersion()
	if major == 1 && minor >= 22 || major > 1 {
		return nil, core.ErrNoIssue
	}

	switch node := n.(type) {
	case *ast.RangeStmt:

		if valueIdent, ok := node.Value.(*ast.Ident); ok {
			if obj := c.Info.ObjectOf(valueIdent); obj != nil {
				if v, ok := obj.(*types.Var); ok {
					r.aliases[v] = struct{}{}
					if r.rightBrace < node.Body.Rbrace {
						r.rightBrace = node.Body.Rbrace
					}
				}
			}
		}

	case *ast.UnaryExpr:

		if node.Pos() > r.rightBrace {
			r.aliases = make(map[*types.Var]struct{})
			r.acceptableAlias = make([]*ast.UnaryExpr, 0)
		}

		if len(r.aliases) == 0 {
			return nil, core.ErrNoIssue
		}

		if containsUnary(r.acceptableAlias, node) {
			return nil, core.ErrNoIssue
		}

		if node.Op == token.AND {
			if identExpr, hasSelector := getIdentExpr(node.X); identExpr != nil {
				if obj := c.Info.ObjectOf(identExpr); obj != nil {
					if v, ok := obj.(*types.Var); ok {
						if _, aliased := r.aliases[v]; aliased {
							_, isPointer := c.Info.TypeOf(identExpr).(*types.Pointer)
							if !hasSelector || !isPointer {
								return c.NewIssue(n, r.ID(), r.What, r.Severity, r.Confidence), nil
							}
						}
					}
				}
			}
		}

	case *ast.ReturnStmt:

		for _, res := range node.Results {
			if unary, ok := res.(*ast.UnaryExpr); ok && unary.Op == token.AND {
				r.acceptableAlias = append(r.acceptableAlias, unary)
			}
		}
	}

	return nil, core.ErrNoIssue
}

func newImplicitAliasing(id string, _ core.Config) (core.Rule, []ast.Node) {
	return &implicitAliasing{
		aliases:         make(map[*types.Var]struct{}),
		rightBrace:      token.NoPos,
		acceptableAlias: make([]*ast.UnaryExpr, 0),
		MetaData:        issue.NewMetaData(id, "Implicit memory aliasing in for loop.", issue.Medium, issue.Medium),
	}, []ast.Node{(*ast.RangeStmt)(nil), (*ast.UnaryExpr)(nil), (*ast.ReturnStmt)(nil)}
}
