package gocritic

import (
	"go/ast"
	"go/token"
	"regexp"
	"sync"
)

var commentedOutImportRE = sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(`(?m)^(?://|/\*)?\s*"([a-zA-Z0-9_/]+)"\s*(?:\*/)?$`) })

func newCommentedOutImport(ctx *context) walker {
	c := &commentedOutImportChecker{ctx: ctx}
	c.importStringRE = commentedOutImportRE()
	return c
}

type commentedOutImportChecker struct {
	ctx *context

	importStringRE *regexp.Regexp
}

func (c *commentedOutImportChecker) walkFile(f *ast.File) {
	for _, decl := range f.Decls {
		decl, ok := decl.(*ast.GenDecl)
		if !ok || decl.Tok != token.IMPORT {
			break
		}

		for _, cg := range f.Comments {
			if cg.Pos() > decl.Rparen {
				break
			}
			if cg.Pos() < decl.Lparen {
				continue
			}

			for _, comment := range cg.List {
				for _, m := range c.importStringRE.FindAllStringSubmatch(comment.Text, -1) {
					c.warn(comment, m[1])
				}
			}
		}
	}
}

func (c *commentedOutImportChecker) warn(cause ast.Node, path string) {
	c.ctx.report(cause, "remove commented-out %q import", path)
}
