package gocritic

import (
	"go/ast"
	"regexp"
	"sync"
)

var todoCommentWithoutDetailRE = sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(`^(//|/\*)?\s*(TODO|FIX|FIXME|BUG)\s*(\*/)?$`) })

func newTodoCommentWithoutDetail(ctx *context) walker {
	c := &todoCommentWithoutCodeChecker{ctx: ctx}
	c.regex = todoCommentWithoutDetailRE()
	return fileWalker(func(f *ast.File) {
		for _, cg := range f.Comments {
			visitCommentGroups(cg, c.visitComment)
		}
	})
}

type todoCommentWithoutCodeChecker struct {
	ctx   *context
	regex *regexp.Regexp
}

func (c *todoCommentWithoutCodeChecker) visitComment(cg *ast.CommentGroup) {
	for _, comment := range cg.List {
		if c.regex.MatchString(comment.Text) {
			c.warn(cg)
			break
		}
	}
}

func (c *todoCommentWithoutCodeChecker) warn(cause ast.Node) {
	c.ctx.report(cause, "may want to add detail/assignee to this TODO/FIXME/BUG comment")
}
