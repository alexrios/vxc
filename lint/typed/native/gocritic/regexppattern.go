package gocritic

import (
	"go/ast"
	"go/constant"
	"regexp"
	"sync"
)

var regexpPatternRE = sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(`[^\\]\.(com|org|info|net|ru|de)\b`) })

func newRegexpPattern(ctx *context) walker {
	c := &regexpPatternChecker{ctx: ctx}
	c.domainRE = regexpPatternRE()
	return ctx.expressions(c.visitExpr, (*ast.CallExpr)(nil))
}

type regexpPatternChecker struct {
	ctx *context

	domainRE *regexp.Regexp
}

func (c *regexpPatternChecker) visitExpr(x ast.Expr) {
	call, ok := x.(*ast.CallExpr)
	if !ok {
		return
	}

	switch qualifiedName(call.Fun) {
	case "regexp.Compile", "regexp.CompilePOSIX", "regexp.MustCompile", "regexp.MustCompilePosix":
		cv := c.ctx.info.Types[call.Args[0]].Value
		if cv == nil || cv.Kind() != constant.String {
			return
		}
		s := constant.StringVal(cv)
		if m := c.domainRE.FindStringSubmatch(s); m != nil {
			c.warnDomain(call.Args[0], m[1])
		}
	}
}

func (c *regexpPatternChecker) warnDomain(cause ast.Expr, domain string) {
	c.ctx.report(cause, "'.%s' should probably be '\\.%s'", domain, domain)
}
