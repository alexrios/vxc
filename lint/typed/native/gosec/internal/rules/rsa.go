package rules

import (
	"fmt"
	"go/ast"

	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/core"
	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/issue"
)

type weakKeyStrength struct {
	callListRule
	bits int
}

func (w *weakKeyStrength) Match(n ast.Node, c *core.Context) (*issue.Issue, error) {
	if callExpr := w.calls.ContainsPkgCallExpr(n, c, false); callExpr != nil {
		if bits, err := core.GetInt(callExpr.Args[1]); err == nil && bits < int64(w.bits) {
			return c.NewIssue(n, w.ID(), w.What, w.Severity, w.Confidence), nil
		}
	}
	return nil, core.ErrNoIssue
}

func newWeakKeyStrength(id string, _ core.Config) (core.Rule, []ast.Node) {
	bits := 2048
	rule := &weakKeyStrength{
		callListRule: newCallListRule(id, fmt.Sprintf("RSA keys should be at least %d bits", bits), issue.Medium, issue.High),
		bits:         bits,
	}
	rule.Add("crypto/rsa", "GenerateKey")
	return rule, []ast.Node{(*ast.CallExpr)(nil)}
}
