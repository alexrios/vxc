package rules

import (
	"go/ast"

	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/core"
	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/issue"
)

type pprofCheck struct {
	issue.MetaData
	importPath string
	importName string
}

func (p *pprofCheck) Match(n ast.Node, c *core.Context) (*issue.Issue, error) {
	if node, ok := n.(*ast.ImportSpec); ok {
		if p.importPath == unquote(node.Path.Value) && node.Name != nil && p.importName == node.Name.Name {
			return c.NewIssue(node, p.ID(), p.What, p.Severity, p.Confidence), nil
		}
	}
	return nil, core.ErrNoIssue
}

func newPprofCheck(id string, _ core.Config) (core.Rule, []ast.Node) {
	return &pprofCheck{
		MetaData:   issue.NewMetaData(id, "Profiling endpoint is automatically exposed on /debug/pprof", issue.High, issue.High),
		importPath: "net/http/pprof",
		importName: "_",
	}, []ast.Node{(*ast.ImportSpec)(nil)}
}
