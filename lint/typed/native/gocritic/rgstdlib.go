package gocritic

import (
	"go/ast"
	"go/token"
	"go/types"
)

func checkHttpNoBody(r *rgRun, n ast.Node) {
	c := n.(*ast.CallExpr)
	if c.Ellipsis.IsValid() {
		return
	}
	const msg = "http.NoBody should be preferred to the nil request body"
	switch len(c.Args) {
	case 3:
		if !isIdentNamed(c.Args[2], "nil") {
			return
		}
		for _, pkg := range []string{"http", "httptest"} {
			if r.isPkgSel(c.Fun, pkg, "NewRequest") {
				r.report(n, nil, []capture{{"method", c.Args[0]}, {"url", c.Args[1]}}, msg, pkg+".NewRequest($method, $url, http.NoBody)")
			}
		}
	case 4:
		if isIdentNamed(c.Args[3], "nil") && r.isPkgSel(c.Fun, "http", "NewRequestWithContext") {
			r.report(n, nil, []capture{{"ctx", c.Args[0]}, {"method", c.Args[1]}, {"url", c.Args[2]}}, msg, "http.NewRequestWithContext($ctx, $method, $url, http.NoBody)")
		}
	}
}

func checkStringConcatSimplify(r *rgRun, n ast.Node) {
	c, ok := r.pkgCall(n, "strings", "Join", 2)
	if !ok {
		return
	}
	lit, ok := c.Args[0].(*ast.CompositeLit)
	if !ok || !sliceOf(lit.Type, "string") || len(lit.Elts) < 2 || len(lit.Elts) > 3 {
		return
	}
	caps := []capture{{"x", lit.Elts[0]}, {"y", lit.Elts[1]}}
	if stringLiteral(c.Args[1], "") {
		if len(lit.Elts) == 2 {
			r.report(n, nil, caps, "", "$x + $y")
		} else {
			r.report(n, nil, append(caps, capture{"z", lit.Elts[2]}), "", "$x + $y + $z")
		}
	} else if len(lit.Elts) == 2 {
		r.report(n, nil, append(caps, capture{"glue", c.Args[1]}), "", "$x + $glue + $y")
	}
}

func checkRedundantSprint(r *rgRun, n ast.Node) {
	c := n.(*ast.CallExpr)
	if c.Ellipsis.IsValid() {
		return
	}
	var x ast.Expr
	switch {
	case len(c.Args) == 1 && r.isPkgSel(c.Fun, "fmt", "Sprint"):
		x = c.Args[0]
	case len(c.Args) == 2 && r.isPkgSel(c.Fun, "fmt", "Sprintf") && (stringLiteral(c.Args[0], "%s") || stringLiteral(c.Args[0], "%v")):
		x = c.Args[1]
	default:
		return
	}
	if r.isString(x) {
		r.report(n, nil, []capture{{"x", x}}, "$x is already string", "$x")
		return
	}
	obj, _, _ := types.LookupFieldOrMethod(r.typeOf(x), false, nil, "String")
	if f, ok := obj.(*types.Func); ok && !r.isNamed(x, "reflect", "Value") {
		sig := f.Signature()
		if sig.Params().Len() == 0 && sig.Results().Len() == 1 && types.Identical(sig.Results().At(0).Type(), types.Typ[types.String]) {
			r.report(n, nil, []capture{{"x", x}}, "use $x.String() instead", "$x.String()")
		}
	}
}

func checkStringsCompare(r *rgRun, n ast.Node) {
	b := n.(*ast.BinaryExpr)
	c, ok := r.pkgCall(b.X, "strings", "Compare", 2)
	if !ok {
		return
	}
	var op string
	switch {
	case b.Op == token.EQL && isIntLit(b.Y, 0):
		op = "=="
	case b.Op == token.EQL && isNegOne(b.Y) || b.Op == token.LSS && isIntLit(b.Y, 0):
		op = "<"
	case b.Op == token.EQL && isIntLit(b.Y, 1) || b.Op == token.GTR && isIntLit(b.Y, 0):
		op = ">"
	default:
		return
	}
	r.report(b, nil, []capture{{"s1", c.Args[0]}, {"s2", c.Args[1]}}, "", "$s1 "+op+" $s2")
}

func checkUncheckedInlineErr(r *rgRun, n ast.Node) {
	s := n.(*ast.IfStmt)
	a, ok := s.Init.(*ast.AssignStmt)
	if !ok || s.Else != nil || a.Tok != token.DEFINE && a.Tok != token.ASSIGN || len(a.Lhs) == 0 || len(a.Rhs) != 1 {
		return
	}
	_, ok = a.Rhs[0].(*ast.CallExpr)
	if !ok {
		return
	}
	b, ok := s.Cond.(*ast.BinaryExpr)
	if !ok || b.Op != token.NEQ || !isIdentNamed(b.Y, "nil") {
		return
	}
	x, y := a.Lhs[len(a.Lhs)-1], b.X
	errType := types.Universe.Lookup("error").Type().Underlying().(*types.Interface)
	if types.Implements(r.typeOf(x), errType) && types.Implements(r.typeOf(y), errType) && r.text(x) != r.text(y) {
		r.report(n, x, []capture{{"err", x}, {"err2", y}}, "$err error is unchecked, maybe intended to check it instead of $err2", "")
	}
}

func checkPreferFilepathJoin(r *rgRun, n ast.Node) {
	b := n.(*ast.BinaryExpr)
	a, ok := b.X.(*ast.BinaryExpr)
	if !ok || a.Op != token.ADD || b.Op != token.ADD || !r.isPkgSel(conversion(a.Y, "string"), "os", "PathSeparator") {
		return
	}
	if r.isString(a.X) && r.isString(b.Y) {
		r.report(n, nil, []capture{{"x", a.X}, {"y", b.Y}}, "filepath.Join($x, $y) should be preferred to the $$", "filepath.Join($x, $y)")
	}
}

func checkTimeExprSimplify(r *rgRun, n ast.Node) {
	b := n.(*ast.BinaryExpr)
	if (b.Op != token.QUO && b.Op != token.MUL) || !isIntLit(b.Y, 1000) || !r.goAtLeast(1, 17) {
		return
	}
	c, ok := call2(b.X, 0)
	if !ok {
		return
	}
	s, ok := c.Fun.(*ast.SelectorExpr)
	if !ok || !r.isNamed(s.X, "time", "Time") && !r.pointerTo(s.X, "time", "Time") {
		return
	}
	var fix string
	switch {
	case b.Op == token.QUO && s.Sel.Name == "Unix":
		fix = "$t.UnixMilli()"
	case b.Op == token.MUL && s.Sel.Name == "UnixNano":
		fix = "$t.UnixMicro()"
	default:
		return
	}
	r.report(n, nil, []capture{{"t", s.X}}, "use "+fix+" instead of $$", fix)
}

func checkExposedSyncMutex(r *rgRun, n ast.Node) {
	d := n.(*ast.GenDecl)
	if d.Tok != token.TYPE || len(d.Specs) != 1 {
		return
	}
	spec := d.Specs[0].(*ast.TypeSpec)
	st, ok := spec.Type.(*ast.StructType)
	if !ok || !spec.Name.IsExported() || spec.Assign.IsValid() {
		return
	}
	for _, name := range []string{"Mutex", "RWMutex"} {
		for _, pointer := range []bool{false, true} {
			for _, f := range st.Fields.List {
				if len(f.Names) != 0 {
					continue
				}
				x := f.Type
				star, isPtr := x.(*ast.StarExpr)
				if isPtr != pointer {
					continue
				}
				prefix := ""
				if isPtr {
					x = star.X
					prefix = "*"
				}
				if r.isPkgSel(x, "sync", name) {
					r.report(n, nil, nil, "don't embed "+prefix+"sync."+name, "")
					return
				}
			}
		}
	}
}
