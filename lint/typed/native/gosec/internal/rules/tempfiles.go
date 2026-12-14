package rules

import (
	"go/ast"
	"regexp"

	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/core"
	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/issue"
)

type badTempFile struct {
	callListRule
	args        *regexp.Regexp
	argCalls    core.CallList
	nestedCalls core.CallList
}

func (t *badTempFile) findTempDirArgs(n ast.Node, c *core.Context, suspect ast.Node) *issue.Issue {
	if s, e := core.GetString(suspect); e == nil {
		if t.args.MatchString(s) {
			return c.NewIssue(n, t.ID(), t.What, t.Severity, t.Confidence)
		}
		return nil
	}
	if ce := t.argCalls.ContainsPkgCallExpr(suspect, c, false); ce != nil {
		return c.NewIssue(n, t.ID(), t.What, t.Severity, t.Confidence)
	}
	if be, ok := suspect.(*ast.BinaryExpr); ok {
		if ops := core.GetBinaryExprOperands(be); len(ops) != 0 {
			return t.findTempDirArgs(n, c, ops[0])
		}
		return nil
	}
	if ce := t.nestedCalls.ContainsPkgCallExpr(suspect, c, false); ce != nil {
		return t.findTempDirArgs(n, c, ce.Args[0])
	}
	return nil
}

func (t *badTempFile) Match(n ast.Node, c *core.Context) (gi *issue.Issue, err error) {
	if node := t.calls.ContainsPkgCallExpr(n, c, false); node != nil {
		return t.findTempDirArgs(n, c, node.Args[0]), nil
	}
	return nil, core.ErrNoIssue
}

func newBadTempFile(id string, _ core.Config) (core.Rule, []ast.Node) {
	rule := &badTempFile{
		callListRule: newCallListRule(id, "File creation in shared tmp directory without using ioutil.Tempfile", issue.Medium, issue.High),
		args:         core.MustCompile(`^(/(usr|var))?/tmp(/.*)?$`),
		argCalls:     core.NewCallList(),
		nestedCalls:  core.NewCallList(),
	}
	rule.Add("io/ioutil", "WriteFile")
	rule.AddAll("os", "Create", "WriteFile")
	rule.argCalls.Add("os", "TempDir")
	rule.nestedCalls.AddAll("path", "Join")
	rule.nestedCalls.Add("path/filepath", "Join")
	return rule, []ast.Node{(*ast.CallExpr)(nil)}
}
