package rules

import (
	"go/ast"

	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/core"
	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/issue"
)

type callListRule struct {
	issue.MetaData
	calls core.CallList
}

func newCallListRule(id, what string, severity, confidence issue.Score) callListRule {
	return callListRule{
		MetaData: issue.NewMetaData(id, what, severity, confidence),
		calls:    core.NewCallList(),
	}
}

func (r *callListRule) Add(selector, ident string) *callListRule {
	r.calls.Add(selector, ident)
	return r
}

func (r *callListRule) AddAll(selector string, idents ...string) *callListRule {
	r.calls.AddAll(selector, idents...)
	return r
}

func (r *callListRule) Match(n ast.Node, c *core.Context) (*issue.Issue, error) {
	if r.calls.ContainsPkgCallExpr(n, c, false) != nil {
		return c.NewIssue(n, r.ID(), r.What, r.Severity, r.Confidence), nil
	}
	return nil, core.ErrNoIssue
}
