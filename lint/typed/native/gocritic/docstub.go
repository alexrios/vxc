package gocritic

import (
	"go/ast"
	"go/token"
	"regexp"
	"strings"
	"sync"
)

var docStubRE = sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(`(?i)^\.\.\.$|^\.$|^xxx\.?$|^whatever\.?$`) })

func newDocStub(ctx *context) walker {
	c := &docStubChecker{ctx: ctx}
	c.stubCommentRE = docStubRE()
	return c
}

type docStubChecker struct {
	ctx *context

	stubCommentRE *regexp.Regexp
}

func (c *docStubChecker) walkFile(f *ast.File) {
	for _, decl := range f.Decls {
		switch decl := decl.(type) {
		case *ast.FuncDecl:
			c.visitDoc(decl, decl.Name, decl.Doc, false)
		case *ast.GenDecl:
			if decl.Tok != token.TYPE {
				continue
			}
			if len(decl.Specs) == 1 {
				spec := decl.Specs[0].(*ast.TypeSpec)

				c.visitDoc(spec, spec.Name, decl.Doc, true)
			}

			for _, spec := range decl.Specs {
				spec := spec.(*ast.TypeSpec)
				c.visitDoc(spec, spec.Name, spec.Doc, true)
			}
		}
	}
}

func (c *docStubChecker) visitDoc(decl ast.Node, sym *ast.Ident, doc *ast.CommentGroup, article bool) {
	if !sym.IsExported() || doc == nil {
		return
	}
	line := strings.TrimSpace(doc.List[0].Text[len("//"):])
	if article {
		for _, a := range []string{"The ", "An ", "A "} {
			if strings.HasPrefix(line, a) {
				line = line[len(a):]
				break
			}
		}
	}
	if !strings.HasPrefix(line, sym.Name) {
		return
	}
	line = strings.TrimSpace(line[len(sym.Name):])

	if c.stubCommentRE.MatchString(line) {
		c.warn(decl)
	}
}

func (c *docStubChecker) warn(cause ast.Node) {
	c.ctx.report(cause, "silencing go lint doc-comment warnings is unadvised")
}
