package gocritic

import (
	"fmt"
	"go/ast"
	"go/token"
	"regexp"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/go-toolsmith/strparse"
)

var commentedOutCodeRE = sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(`\w+\s+\([^)]*\)\s*$`) })

func newCommentedOutCode(ctx *context) walker {
	c := &commentedOutCodeChecker{ctx: ctx}
	c.minLength = ctx.params.Int("minLength")
	c.notQuiteFuncCall = commentedOutCodeRE()
	return fileWalker(func(f *ast.File) {
		comments := f.Comments
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || !c.enterFunc(fn) {
				continue
			}
			for len(comments) > 0 && comments[0].Pos() <= fn.End() {
				if comments[0].Pos() >= fn.Pos() {
					visitCommentGroups(comments[0], c.visitLocalComment)
				}
				comments = comments[1:]
			}
		}
	})
}

type commentedOutCodeChecker struct {
	ctx *context
	fn  *ast.FuncDecl

	notQuiteFuncCall *regexp.Regexp
	minLength        int
}

func (c *commentedOutCodeChecker) enterFunc(fn *ast.FuncDecl) bool {
	c.fn = fn
	return fn.Body != nil
}

func (c *commentedOutCodeChecker) visitLocalComment(cg *ast.CommentGroup) {
	s := cg.Text()

	markers := []string{
		"TODO",

		"http://",
		"https://",

		"e.g. ",
	}
	for _, m := range markers {
		if strings.Contains(s, m) {
			return
		}
	}

	cond := utf8.RuneCountInString(s) < c.minLength &&
		!strings.Contains(s, "print") &&
		!strings.Contains(s, "fmt.") &&
		!strings.Contains(s, "log.")
	if cond {
		return
	}

	if c.notQuiteFuncCall.MatchString(s) {
		return
	}

	if c.isExampleOutputComment(s) {
		return
	}

	stmt := strparse.Stmt(s)

	if c.isPermittedStmt(stmt) {
		return
	}

	if stmt != strparse.BadStmt {
		c.warn(cg)
		return
	}

	if len(cg.List) == 1 && !strings.Contains(s, "\n") {
		return
	}

	stmt = strparse.Stmt(fmt.Sprintf("{ %s }", s))

	if stmt, ok := stmt.(*ast.BlockStmt); ok && len(stmt.List) != 0 {
		c.warn(cg)
	}
}

func (c *commentedOutCodeChecker) isExampleOutputComment(s string) bool {
	return len(c.fn.Type.Params.List) == 0 && strings.HasPrefix(c.fn.Name.Name, "Example") && strings.Contains(s, "Output:")
}

func (c *commentedOutCodeChecker) isPermittedStmt(stmt ast.Stmt) bool {
	switch stmt := stmt.(type) {
	case *ast.ExprStmt:
		return c.isPermittedExpr(stmt.X)
	case *ast.LabeledStmt:
		return c.isPermittedStmt(stmt.Stmt)
	case *ast.DeclStmt:
		decl := stmt.Decl.(*ast.GenDecl)
		return decl.Tok == token.TYPE
	default:
		return false
	}
}

func (c *commentedOutCodeChecker) isPermittedExpr(x ast.Expr) bool {
	switch x := x.(type) {
	case *ast.CallExpr:
		return false
	case *ast.UnaryExpr:

		return x.Op != token.ARROW
	default:
		return true
	}
}

func (c *commentedOutCodeChecker) warn(cause ast.Node) {
	c.ctx.report(cause, "may want to remove commented-out code")
}
