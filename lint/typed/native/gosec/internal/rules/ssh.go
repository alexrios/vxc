package rules

import (
	"go/ast"

	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/core"
	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/issue"
)

type sshHostKey struct {
	callListRule
}

func newSSHHostKey(id string, _ core.Config) (core.Rule, []ast.Node) {

	rule := &sshHostKey{newCallListRule(id, "Use of ssh InsecureIgnoreHostKey should be audited", issue.Medium, issue.High)}
	rule.Add("golang.org/x/crypto/ssh", "InsecureIgnoreHostKey")
	return rule, []ast.Node{(*ast.CallExpr)(nil)}
}
