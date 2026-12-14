package rules

import (
	"go/ast"

	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/core"
	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/issue"
)

type httpServeWithoutTimeouts struct {
	callListRule
}

func newHTTPServeWithoutTimeouts(id string, _ core.Config) (core.Rule, []ast.Node) {
	rule := &httpServeWithoutTimeouts{
		callListRule: newCallListRule(id, "Use of net/http serve function that has no support for setting timeouts", issue.Medium, issue.High),
	}
	rule.AddAll("net/http", "ListenAndServe", "ListenAndServeTLS", "Serve", "ServeTLS")
	return rule, []ast.Node{(*ast.CallExpr)(nil)}
}
