package rules

import (
	"go/ast"

	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/core"
	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/issue"
)

type weakCryptoUsage struct {
	callListRule
}

func newUsesWeakCryptographyHash(id string, _ core.Config) (core.Rule, []ast.Node) {
	rule := &weakCryptoUsage{newCallListRule(id, "Use of weak cryptographic primitive", issue.Medium, issue.High)}
	rule.AddAll("crypto/md5", "New", "Sum").AddAll("crypto/sha1", "New", "Sum")
	return rule, []ast.Node{(*ast.CallExpr)(nil)}
}

func newUsesWeakCryptographyEncryption(id string, _ core.Config) (core.Rule, []ast.Node) {
	rule := &weakCryptoUsage{newCallListRule(id, "Use of weak cryptographic primitive", issue.Medium, issue.High)}
	rule.AddAll("crypto/des", "NewCipher", "NewTripleDESCipher").Add("crypto/rc4", "NewCipher")
	return rule, []ast.Node{(*ast.CallExpr)(nil)}
}

func newUsesWeakDeprecatedCryptographyHash(id string, _ core.Config) (core.Rule, []ast.Node) {
	rule := &weakCryptoUsage{newCallListRule(id, "Use of deprecated weak cryptographic primitive", issue.Medium, issue.High)}
	rule.Add("golang.org/x/crypto/md4", "New").Add("golang.org/x/crypto/ripemd160", "New")
	return rule, []ast.Node{(*ast.CallExpr)(nil)}
}
