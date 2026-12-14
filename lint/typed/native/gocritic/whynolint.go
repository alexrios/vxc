package gocritic

import (
	"go/ast"
	"regexp"
	"strings"
	"sync"
)

var whyNoLintRE = sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(`^// *nolint(?::[^ ]+)? *(.*)$`) })

func newWhyNoLint(ctx *context) walker {
	c := &whyNoLintChecker{ctx: ctx}
	c.re = whyNoLintRE()
	return fileWalker(func(f *ast.File) {
		for _, cg := range f.Comments {
			visitCommentGroups(cg, c.visitComment)
		}
	})
}

type whyNoLintChecker struct {
	ctx *context
	re  *regexp.Regexp
}

func (c *whyNoLintChecker) visitComment(cg *ast.CommentGroup) {
	if strings.HasPrefix(cg.List[0].Text, "/*") {
		return
	}
	for _, comment := range cg.List {
		sl := c.re.FindStringSubmatch(comment.Text)
		if len(sl) < 2 {
			continue
		}

		if s := sl[1]; !strings.HasPrefix(s, "//") || strings.TrimPrefix(s, "//") == "" {
			c.ctx.report(cg, "include an explanation for nolint directive")
			return
		}
	}
}
