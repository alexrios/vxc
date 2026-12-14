package rules

import (
	"go/ast"

	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/core"
	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/issue"
)

type usingUnsafe struct {
	callListRule
}

func newUsingUnsafe(id string, _ core.Config) (core.Rule, []ast.Node) {
	rule := &usingUnsafe{
		callListRule: newCallListRule(id, "Use of unsafe calls should be audited", issue.Low, issue.High),
	}
	rule.AddAll("unsafe", "Pointer", "String", "StringData", "Slice", "SliceData")
	return rule, []ast.Node{(*ast.CallExpr)(nil)}
}
