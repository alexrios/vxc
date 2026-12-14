package rules

import (
	"go/ast"
	"go/token"

	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/astutils"
	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/lint"
)

// AtomicRule detects direct writes that defeat atomic updates.
type AtomicRule struct{}

// Apply reports atomic additions assigned directly back to the updated variable.
func (r *AtomicRule) Apply(file *lint.File, args lint.Arguments) []lint.Failure {
	return lint.RunVisitor(file, r, args)
}

// NewVisitor returns the AST visitor and failure collector for "atomic".
func (r *AtomicRule) NewVisitor(file *lint.File, _ lint.Arguments) (ast.Visitor, func() []lint.Failure) {
	var failures []lint.Failure
	walker := atomic{
		onFailure: func(failure lint.Failure) {
			failures = append(failures, failure)
		},
	}

	return &walker, func() []lint.Failure { return failures }
}

// Name returns the revive rule name "atomic".
func (*AtomicRule) Name() string {
	return "atomic"
}

type atomic struct {
	onFailure func(lint.Failure)
}

func (w *atomic) Visit(node ast.Node) ast.Visitor {
	n, ok := node.(*ast.AssignStmt)
	if !ok {
		return w
	}

	if len(n.Lhs) != len(n.Rhs) {
		return nil
	}
	if len(n.Lhs) == 1 && n.Tok == token.DEFINE {
		return nil
	}

	for i, right := range n.Rhs {
		call, ok := right.(*ast.CallExpr)
		if !ok {
			continue
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			continue
		}
		switch sel.Sel.Name {
		case "AddInt32", "AddInt64", "AddUint32", "AddUint64", "AddUintptr":
			left := n.Lhs[i]
			if len(call.Args) != 2 {
				continue
			}
			arg := call.Args[0]
			broken := false

			if uarg, ok := arg.(*ast.UnaryExpr); ok && uarg.Op == token.AND {
				broken = astutils.GoFmt(left) == astutils.GoFmt(uarg.X)
			} else if star, ok := left.(*ast.StarExpr); ok {
				broken = astutils.GoFmt(star.X) == astutils.GoFmt(arg)
			}

			if broken {
				w.onFailure(lint.Failure{
					Category:   lint.FailureCategoryLogic,
					Confidence: 1,
					Failure:    "direct assignment to atomic value",
					Node:       n,
				})
			}
		}
	}
	return w
}
