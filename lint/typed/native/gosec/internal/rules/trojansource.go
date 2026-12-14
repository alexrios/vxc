package rules

import (
	"go/ast"
	"os"

	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/core"
	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/issue"
)

type trojanSource struct {
	issue.MetaData
	bidiChars map[rune]struct{}
}

func (r *trojanSource) Match(node ast.Node, c *core.Context) (*issue.Issue, error) {
	if file, ok := node.(*ast.File); ok {
		fobj := c.FileSet.File(file.Pos())
		if fobj == nil {
			return nil, core.ErrNoIssue
		}

		content, err := os.ReadFile(fobj.Name())
		if err != nil {
			return nil, core.ErrNoIssue
		}

		for _, ch := range string(content) {
			if _, exists := r.bidiChars[ch]; exists {
				return c.NewIssue(node, r.ID(), r.What, r.Severity, r.Confidence), nil
			}
		}
	}

	return nil, core.ErrNoIssue
}

func newTrojanSource(id string, _ core.Config) (core.Rule, []ast.Node) {
	return &trojanSource{
		MetaData: issue.NewMetaData(id, "Potential Trojan Source vulnerability via use of bidirectional text control characters", issue.High, issue.Medium),
		bidiChars: map[rune]struct{}{
			'\u202a': {},
			'\u202b': {},
			'\u202c': {},
			'\u202d': {},
			'\u202e': {},
			'\u2066': {},
			'\u2067': {},
			'\u2068': {},
			'\u2069': {},
			'\u200e': {},
			'\u200f': {},
		},
	}, []ast.Node{(*ast.File)(nil)}
}
