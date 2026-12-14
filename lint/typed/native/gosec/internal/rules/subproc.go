package rules

import (
	"go/ast"
	"go/token"
	"go/types"

	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/core"
	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/issue"
)

type subprocess struct {
	callListRule
}

func getEnclosingBodyStart(pos token.Pos, ctx *core.Context) token.Pos {
	if ctx.Root == nil {
		return token.NoPos
	}
	var bodyStart token.Pos
	ast.Inspect(ctx.Root, func(n ast.Node) bool {
		var body *ast.BlockStmt
		switch f := n.(type) {
		case *ast.FuncDecl:
			body = f.Body
		case *ast.FuncLit:
			body = f.Body
		}
		if body != nil && body.Pos() <= pos && pos < body.End() && body.Lbrace.IsValid() {
			bodyStart = body.Lbrace
		}
		return true
	})
	return bodyStart
}

func (r *subprocess) Match(n ast.Node, c *core.Context) (*issue.Issue, error) {
	if node := r.calls.ContainsPkgCallExpr(n, c, false); node != nil {
		args := node.Args
		if r.isContext(n, c) {
			args = args[1:]
		}
		for i, arg := range args {
			if ident, ok := arg.(*ast.Ident); ok {
				obj := c.Info.ObjectOf(ident)
				if v, ok := obj.(*types.Var); ok {

					if i == 0 {
						if v.IsField() {
							continue
						}
						bodyStart := getEnclosingBodyStart(ident.Pos(), c)
						if bodyStart != token.NoPos && obj.Pos() < bodyStart {
							continue
						}
					}

					if !core.TryResolve(ident, c) {
						return c.NewIssue(n, r.ID(), "Subprocess launched with variable", issue.Medium, issue.High), nil
					}
				}
			} else if !core.TryResolve(arg, c) {

				return c.NewIssue(n, r.ID(), "Subprocess launched with a potential tainted input or cmd arguments", issue.Medium, issue.High), nil
			}
		}
	}
	return nil, core.ErrNoIssue
}

func (r *subprocess) isContext(n ast.Node, ctx *core.Context) bool {
	selector, indent, err := core.GetCallInfo(n, ctx)
	if err != nil {
		return false
	}
	if selector == "exec" && indent == "CommandContext" {
		return true
	}
	return false
}

func newSubproc(id string, _ core.Config) (core.Rule, []ast.Node) {
	rule := &subprocess{newCallListRule(id, "Subprocess launched with variable", issue.Medium, issue.High)}
	rule.Add("os/exec", "Command")
	rule.Add("os/exec", "CommandContext")
	rule.Add("syscall", "Exec")
	rule.Add("syscall", "ForkExec")
	rule.Add("syscall", "StartProcess")
	rule.Add("golang.org/x/sys/execabs", "Command")
	rule.Add("golang.org/x/sys/execabs", "CommandContext")
	return rule, []ast.Node{(*ast.CallExpr)(nil)}
}
