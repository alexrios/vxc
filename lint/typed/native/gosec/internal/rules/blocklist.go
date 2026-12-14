package rules

import (
	"go/ast"
	"strings"

	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/core"
	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/issue"
)

type blocklistedImport struct {
	issue.MetaData
	Blocklisted map[string]string
}

func unquote(original string) string {
	cleaned := strings.TrimSpace(original)
	cleaned = strings.TrimLeft(cleaned, `"`)
	return strings.TrimRight(cleaned, `"`)
}

func (r *blocklistedImport) Match(n ast.Node, c *core.Context) (*issue.Issue, error) {
	if node, ok := n.(*ast.ImportSpec); ok {
		if description, ok := r.Blocklisted[unquote(node.Path.Value)]; ok {
			return c.NewIssue(node, r.ID(), description, r.Severity, r.Confidence), nil
		}
	}
	return nil, core.ErrNoIssue
}

func newBlocklistedImports(id string, _ core.Config, blocklist map[string]string) (core.Rule, []ast.Node) {
	return &blocklistedImport{
		MetaData:    issue.NewMetaData(id, "", issue.Medium, issue.High),
		Blocklisted: blocklist,
	}, []ast.Node{(*ast.ImportSpec)(nil)}
}

func newBlocklistedImportMD5(id string, conf core.Config) (core.Rule, []ast.Node) {
	return newBlocklistedImports(id, conf, map[string]string{
		"crypto/md5": "Blocklisted import crypto/md5: weak cryptographic primitive",
	})
}

func newBlocklistedImportDES(id string, conf core.Config) (core.Rule, []ast.Node) {
	return newBlocklistedImports(id, conf, map[string]string{
		"crypto/des": "Blocklisted import crypto/des: weak cryptographic primitive",
	})
}

func newBlocklistedImportRC4(id string, conf core.Config) (core.Rule, []ast.Node) {
	return newBlocklistedImports(id, conf, map[string]string{
		"crypto/rc4": "Blocklisted import crypto/rc4: weak cryptographic primitive",
	})
}

func newBlocklistedImportCGI(id string, conf core.Config) (core.Rule, []ast.Node) {
	return newBlocklistedImports(id, conf, map[string]string{
		"net/http/cgi": "Blocklisted import net/http/cgi: Go versions < 1.6.3 are vulnerable to Httpoxy attack: (CVE-2016-5386)",
	})
}

func newBlocklistedImportSHA1(id string, conf core.Config) (core.Rule, []ast.Node) {
	return newBlocklistedImports(id, conf, map[string]string{
		"crypto/sha1": "Blocklisted import crypto/sha1: weak cryptographic primitive",
	})
}

func newBlocklistedImportMD4(id string, conf core.Config) (core.Rule, []ast.Node) {
	return newBlocklistedImports(id, conf, map[string]string{
		"golang.org/x/crypto/md4": "Blocklisted import golang.org/x/crypto/md4: deprecated and weak cryptographic primitive",
	})
}

func newBlocklistedImportRIPEMD160(id string, conf core.Config) (core.Rule, []ast.Node) {
	return newBlocklistedImports(id, conf, map[string]string{
		"golang.org/x/crypto/ripemd160": "Blocklisted import golang.org/x/crypto/ripemd160: deprecated and weak cryptographic primitive",
	})
}
