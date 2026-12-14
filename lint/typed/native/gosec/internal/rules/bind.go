package rules

import (
	"go/ast"
	"regexp"

	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/core"
	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/issue"
)

type bindsToAllNetworkInterfaces struct {
	callListRule
	pattern *regexp.Regexp
}

func (r *bindsToAllNetworkInterfaces) Match(n ast.Node, c *core.Context) (*issue.Issue, error) {
	callExpr := r.calls.ContainsPkgCallExpr(n, c, false)
	if callExpr == nil {
		return nil, core.ErrNoIssue
	}
	if len(callExpr.Args) > 1 {
		arg := callExpr.Args[1]
		if bl, ok := arg.(*ast.BasicLit); ok {
			if arg, err := core.GetString(bl); err == nil {
				if r.pattern.MatchString(arg) {
					return c.NewIssue(n, r.ID(), r.What, r.Severity, r.Confidence), nil
				}
			}
		} else if ident, ok := arg.(*ast.Ident); ok {
			values := core.GetIdentStringValues(ident)
			for _, value := range values {
				if r.pattern.MatchString(value) {
					return c.NewIssue(n, r.ID(), r.What, r.Severity, r.Confidence), nil
				}
			}
		}
	} else if len(callExpr.Args) > 0 {
		values := core.GetCallStringArgsValues(callExpr.Args[0], c)
		for _, value := range values {
			if r.pattern.MatchString(value) {
				return c.NewIssue(n, r.ID(), r.What, r.Severity, r.Confidence), nil
			}
		}
	}
	return nil, core.ErrNoIssue
}

func newBindsToAllNetworkInterfaces(id string, _ core.Config) (core.Rule, []ast.Node) {
	rule := &bindsToAllNetworkInterfaces{
		callListRule: newCallListRule(id, "Binds to all network interfaces", issue.Medium, issue.High),
		pattern:      core.MustCompile(`^(0.0.0.0|:).*$`),
	}
	rule.Add("net", "Listen").Add("crypto/tls", "Listen")
	return rule, []ast.Node{(*ast.CallExpr)(nil)}
}
