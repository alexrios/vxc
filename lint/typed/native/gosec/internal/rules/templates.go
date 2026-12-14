package rules

import (
	"go/ast"

	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/core"
	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/issue"
)

type templateCheck struct {
	callListRule
}

func (t *templateCheck) Match(n ast.Node, c *core.Context) (*issue.Issue, error) {
	if call := t.calls.ContainsPkgCallExpr(n, c, false); call != nil {
		for _, arg := range call.Args {
			if _, ok := arg.(*ast.BasicLit); !ok {
				return c.NewIssue(n, t.ID(), t.What, t.Severity, t.Confidence), nil
			}
		}
	}
	return nil, core.ErrNoIssue
}

func newTemplateCheck(id string, _ core.Config) (core.Rule, []ast.Node) {
	rule := &templateCheck{newCallListRule(id,
		"The used method does not auto-escape HTML. This can potentially lead to 'Cross-site Scripting' vulnerabilities, in case the attacker controls the input.",
		issue.Medium, issue.Low)}
	rule.AddAll("html/template", "CSS", "HTML", "HTMLAttr", "JS", "JSStr", "Srcset", "URL")
	return rule, []ast.Node{(*ast.CallExpr)(nil)}
}
