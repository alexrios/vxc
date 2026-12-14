package gocritic

import (
	"go/ast"
	"go/token"
	"go/types"
)

type arguments []ast.Expr

func (a arguments) Pos() token.Pos {
	if len(a) == 0 {
		return token.NoPos
	}
	return a[0].Pos()
}

func (a arguments) End() token.Pos {
	if len(a) == 0 {
		return token.NoPos
	}
	return a[len(a)-1].End()
}

func (r *rgRun) writeCall(c *ast.CallExpr) (w, s ast.Expr, method string) {
	if c.Ellipsis.IsValid() {
		return
	}
	if len(c.Args) == 2 && r.isPkgSel(c.Fun, "io", "WriteString") {
		return c.Args[0], c.Args[1], "io.WriteString"
	}
	if len(c.Args) != 1 {
		return
	}
	sel, ok := c.Fun.(*ast.SelectorExpr)
	if !ok {
		return
	}
	switch sel.Sel.Name {
	case "Write":
		return sel.X, sliceConversion(c.Args[0], "byte"), "Write"
	case "WriteString":
		return sel.X, c.Args[0], "WriteString"
	}
	return
}

func (r *rgRun) stringWriter(w ast.Expr) bool {
	return r.hasMethod(w, "WriteString", types.Typ[types.String], types.Typ[types.Int])
}

func checkPreferFprint(r *rgRun, n ast.Node) {
	w, s, method := r.writeCall(n.(*ast.CallExpr))
	print, ok := s.(*ast.CallExpr)
	if !ok {
		return
	}
	sel, ok := print.Fun.(*ast.SelectorExpr)
	if !ok {
		return
	}
	name := sel.Sel.Name
	switch name {
	case "Sprint", "Sprintf", "Sprintln":
	default:
		return
	}
	if !r.isPkgSel(sel, "fmt", name) {
		return
	}
	if method != "io.WriteString" && !r.hasMethod(w, "Write", types.NewSlice(types.Typ[types.Byte]), types.Typ[types.Int]) {
		return
	}
	if method == "WriteString" && !r.stringWriter(w) {
		return
	}
	fix := "fmt.F" + name[1:] + "($w, $args)"
	msg := ""
	if method == "Write" {
		msg = fix + " should be preferred to the $$"
	}
	r.report(n, nil, []capture{{"w", w}, {"args", arguments(print.Args)}}, msg, fix)
}

func checkPreferStringWriter(r *rgRun, n ast.Node) {
	w, s, method := r.writeCall(n.(*ast.CallExpr))
	if s != nil && method != "WriteString" && r.stringWriter(w) {
		r.report(n, nil, []capture{{"w", w}, {"s", s}}, "$w.WriteString($s) should be preferred to the $$", "$w.WriteString($s)")
	}
}

func checkPreferDecodeRune(r *rgRun, n ast.Node) {
	x := n.(*ast.IndexExpr)
	if !isIntLit(x.Index, 0) {
		return
	}
	if s := sliceConversion(x.X, "rune"); s != nil && r.isString(s) {
		r.report(x, nil, []capture{{"s", s}}, "consider replacing $$ with utf8.DecodeRuneInString($s)", "")
	}
}

func checkSliceClear(r *rgRun, n ast.Node) {
	loop := n.(*ast.ForStmt)
	if len(loop.Body.List) != 1 {
		return
	}
	i, init, ok := singleAssign(loop.Init, token.DEFINE)
	if !ok || !isIntLit(init, 0) {
		return
	}
	cmp, ok := loop.Cond.(*ast.BinaryExpr)
	if !ok || cmp.Op != token.LSS || !eq(cmp.X, i) {
		return
	}
	xs := conversion(cmp.Y, "len")
	inc, ok := loop.Post.(*ast.IncDecStmt)
	if !ok || xs == nil || inc.Tok != token.INC || !eq(inc.X, i) {
		return
	}
	lhs, zero, ok := singleAssign(loop.Body.List[0], token.ASSIGN)
	idx, isIndex := lhs.(*ast.IndexExpr)
	if ok && isIndex && eq(idx.X, xs) && eq(idx.Index, i) && r.isZeroInt(zero) {
		r.report(n, nil, nil, "rewrite as for-range so compiler can recognize this pattern", "")
	}
}

func statementCall(s ast.Stmt) *ast.CallExpr {
	if expr, ok := s.(*ast.ExprStmt); ok {
		c, _ := expr.X.(*ast.CallExpr)
		return c
	}
	return nil
}

func lockMethod(s ast.Stmt) *ast.SelectorExpr {
	c := statementCall(s)
	if d, ok := s.(*ast.DeferStmt); ok {
		c = d.Call
	}
	if c == nil || len(c.Args) != 0 {
		return nil
	}
	sel, _ := c.Fun.(*ast.SelectorExpr)
	return sel
}

func checkBadLock(r *rgRun, n ast.Node) {
	for _, list := range stmtLists(n) {
		for i := 1; i < len(list); i++ {
			if _, ok := list[i-1].(*ast.ExprStmt); !ok {
				continue
			}
			a := lockMethod(list[i-1])
			if a == nil || a.Sel.Name != "Lock" && a.Sel.Name != "RLock" {
				continue
			}
			b := lockMethod(list[i])
			if b == nil || r.text(a.X) != r.text(b.X) {
				continue
			}
			_, deferred := list[i].(*ast.DeferStmt)
			unlock, other := "Unlock", "RUnlock"
			if a.Sel.Name == "RLock" {
				unlock, other = other, unlock
			}
			switch {
			case !deferred && b.Sel.Name == unlock:
				r.report(n, b.X, nil, "defer is missing, mutex is unlocked immediately", "")
			case deferred && b.Sel.Name == other:
				r.report(n, b.X, nil, "suspicious unlock, maybe "+unlock+" was intended?", "")
			case deferred && b.Sel.Name == a.Sel.Name:
				r.report(n, b.X, []capture{{"mu1", a.X}}, "maybe defer $mu1."+unlock+"() was intended?", "")
			}
		}
	}
}

func checkBadSorting(r *rgRun, n ast.Node) {
	x, rhs, ok := singleAssign2(n)
	if !ok {
		return
	}
	c, ok := call2(rhs, 1)
	if !ok || !eq(x, c.Args[0]) {
		return
	}
	sel, ok := c.Fun.(*ast.SelectorExpr)
	if !ok {
		return
	}
	name := sel.Sel.Name
	var elem types.BasicKind
	var fn string
	switch name {
	case "IntSlice":
		elem, fn = types.Int, "Ints"
	case "Float64Slice":
		elem, fn = types.Float64, "Float64s"
	case "StringSlice":
		elem, fn = types.String, "Strings"
	default:
		return
	}
	if !r.isPkgSel(sel, "sort", name) || !r.sliceType(x, elem) {
		return
	}
	if elem == types.Float64 {
		name = fn
	}
	r.report(n, nil, []capture{{"x", x}}, "suspicious sort."+name+" usage, maybe sort."+fn+" was intended?", "sort."+fn+"($x)")
}
