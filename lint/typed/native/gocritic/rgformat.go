package gocritic

import (
	"go/ast"
	"go/token"
	"strings"
)

func checkDynamicFmtString(r *rgRun, n ast.Node) {
	c, ok := r.pkgCall(n, "fmt", "Errorf", 1)
	if !ok {
		return
	}
	x := c.Args[0]
	if !r.isConst(x) {
		r.report(n, nil, []capture{{"f", x}}, `use errors.New($f) or fmt.Errorf("%s", $f) instead`, "errors.New($f)")
	} else if f, ok := x.(*ast.CallExpr); ok && !f.Ellipsis.IsValid() {
		r.report(n, nil, []capture{{"f", f.Fun}, {"args", arguments(f.Args)}}, `use errors.New($f($*args)) or fmt.Errorf("%s", $f($*args)) instead`, "errors.New($f($*args))")
	}
}

func checkEmptyDecl(r *rgRun, n ast.Node) {
	d := n.(*ast.GenDecl)
	if len(d.Specs) == 0 && (d.Tok == token.VAR || d.Tok == token.CONST || d.Tok == token.TYPE) {
		r.report(n, nil, nil, "empty "+d.Tok.String()+"() block", "")
	}
}

func checkYodaStyleExpr(r *rgRun, n ast.Node) {
	b := n.(*ast.BinaryExpr)
	if b.Op != token.EQL && b.Op != token.NEQ {
		return
	}
	if _, ok := b.Y.(*ast.BasicLit); ok {
		return
	}
	if _, lit := b.X.(*ast.BasicLit); !lit && !isIdentNamed(b.X, "nil") {
		return
	}
	r.report(n, nil, []capture{{"constval", b.X}, {"x", b.Y}}, "consider to change order in expression to $x "+b.Op.String()+" $constval", "")
}

func checkSprintfQuotedString(r *rgRun, n ast.Node) {
	c := n.(*ast.CallExpr)
	if len(c.Args) == 0 || !r.isPkgSel(c.Fun, "fmt", "Sprintf") {
		return
	}
	s := r.text(c.Args[0])
	if len(s) < 2 || s[0] != s[len(s)-1] || strings.Contains(s, "\n") {
		return
	}
	if s[0] == '`' && strings.Contains(s, `"%s"`) || s[0] == '"' && strings.Contains(s, `\"%s\"`) {
		r.report(n, nil, nil, `use %q instead of "%s" for quoted strings`, "")
	} else if s[0] == '"' && strings.Contains(s, "`%s`") {
		r.report(n, nil, nil, "use %#q instead of \"`%s`\" for backquoted strings", "")
	}
}

func checkDeferUnlambda(r *rgRun, n ast.Node) {
	outer := n.(*ast.DeferStmt).Call
	lit, ok := outer.Fun.(*ast.FuncLit)
	if !ok || len(outer.Args) != 0 || len(lit.Body.List) != 1 || lit.Type.Params.NumFields() != 0 || lit.Type.Results != nil {
		return
	}
	call := statementCall(lit.Body.List[0])
	if call == nil {
		return
	}
	for _, arg := range call.Args {
		if !r.isConst(arg) {
			return
		}
	}
	switch f := call.Fun.(type) {
	case *ast.Ident:
		if f.Name != "panic" && f.Name != "recover" {
			r.report(n, nil, []capture{{"f", f}, {"args", arguments(call.Args)}}, "can rewrite as `defer $f($args)`", "")
		}
	case *ast.SelectorExpr:
		if r.isPackage(f.X) {
			r.report(n, nil, []capture{{"pkg", f.X}, {"f", f.Sel}, {"args", arguments(call.Args)}}, "can rewrite as `defer $pkg.$f($args)`", "")
		}
	}
}

func checkEmptyStringTest(r *rgRun, n ast.Node) {
	b := n.(*ast.BinaryExpr)
	if !isIntLit(b.Y, 0) {
		return
	}
	s := conversion(b.X, "len")
	if s == nil || !r.isString(s) {
		return
	}
	var op string
	switch b.Op {
	case token.NEQ, token.GTR:
		op = "!="
	case token.EQL, token.LEQ:
		op = "=="
	default:
		return
	}
	r.report(n, nil, []capture{{"s", s}}, "replace `$$` with `$s "+op+" \"\"`", "")
}
