package gocritic

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
)

func (r *rgRun) foldArg(x ast.Expr, pkg string) (ast.Expr, string) {
	if c, ok := call2(x, 1); ok {
		for _, name := range []string{"ToLower", "ToUpper"} {
			if r.isPkgSel(c.Fun, pkg, name) {
				return c.Args[0], name
			}
		}
	}
	return x, ""
}

func checkEqualFold(r *rgRun, n ast.Node) {
	var x, y ast.Expr
	pkg, neg := "strings", ""
	if b, ok := n.(*ast.BinaryExpr); ok && (b.Op == token.EQL || b.Op == token.NEQ) {
		x, y = b.X, b.Y
		if b.Op == token.NEQ {
			neg = "!"
		}
	} else if c, ok := r.pkgCall(n, "bytes", "Equal", 2); ok {
		x, y, pkg = c.Args[0], c.Args[1], "bytes"
	} else {
		return
	}
	x, l := r.foldArg(x, pkg)
	y, h := r.foldArg(y, pkg)
	if l == "" && h == "" || l != "" && h != "" && l != h || !r.isPure(x) || !r.isPure(y) || r.text(x) == r.text(y) {
		return
	}
	fix := neg + pkg + ".EqualFold($x, $y)"
	r.report(n, nil, []capture{{"x", x}, {"y", y}}, "consider replacing with "+fix, fix)
}

func conversion(x ast.Expr, name string) ast.Expr {
	if c, ok := call2(x, 1); ok && isIdentNamed(c.Fun, name) {
		return c.Args[0]
	}
	return nil
}

func checkIndexAlloc(r *rgRun, n ast.Node) {
	c, ok := r.pkgCall(n, "strings", "Index", 2)
	if !ok {
		return
	}
	x, y := conversion(c.Args[0], "string"), c.Args[1]
	if x != nil && r.isPure(x) && r.isPure(y) {
		r.report(n, nil, []capture{{"x", x}, {"y", y}}, "consider replacing $$ with bytes.Index($x, []byte($y))", "")
	}
}

func sliceOf(x ast.Expr, name string) bool {
	a, ok := x.(*ast.ArrayType)
	return ok && a.Len == nil && isIdentNamed(a.Elt, name)
}

func sliceConversion(x ast.Expr, name string) ast.Expr {
	if c, ok := call2(x, 1); ok && sliceOf(c.Fun, name) {
		return c.Args[0]
	}
	return nil
}

func (r *rgRun) byteString(x ast.Expr) ast.Expr {
	b := conversion(x, "string")
	if b != nil && r.sliceType(b, types.Byte) {
		return b
	}
	return nil
}

func stringLiteral(x ast.Expr, value string) bool {
	lit, ok := x.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return false
	}
	v := constant.MakeFromLiteral(lit.Value, token.STRING, 0)
	return constant.StringVal(v) == value
}

func checkStringXbytes(r *rgRun, n ast.Node) {
	switch c := n.(type) {
	case *ast.BinaryExpr:
		if c.Op != token.EQL && c.Op != token.NEQ {
			return
		}
		x := r.byteString(c.X)
		if x == nil {
			return
		}
		if stringLiteral(c.Y, "") {
			r.report(c, nil, []capture{{"b", x}}, "", "len($b) "+c.Op.String()+" 0")
		} else if y := r.byteString(c.Y); y != nil {
			fix := "bytes.Equal($x, $y)"
			if c.Op == token.NEQ {
				fix = "!" + fix
			}
			r.report(c, nil, []capture{{"x", x}, {"y", y}}, "", fix)
		}
	case *ast.CallExpr:
		if c.Ellipsis.IsValid() || len(c.Args) < 1 || len(c.Args) > 2 {
			return
		}
		if len(c.Args) == 2 && isIdentNamed(c.Fun, "copy") {
			if x := sliceConversion(c.Args[1], "byte"); x != nil {
				r.report(c, nil, []capture{{"s", x}}, "can simplify `[]byte($s)` to `$s`", "")
			}
			return
		}
		if len(c.Args) == 1 && isIdentNamed(c.Fun, "len") {
			if b := r.byteString(c.Args[0]); b != nil {
				r.report(c, nil, []capture{{"b", b}}, "", "len($b)")
			}
			return
		}
		sel, ok := c.Fun.(*ast.SelectorExpr)
		if !ok {
			return
		}
		x := sliceConversion(c.Args[0], "byte")
		if x == nil || !r.isString(x) || !r.pointerTo(sel.X, "regexp", "Regexp") {
			return
		}
		caps := []capture{{"s", x}, {"re", sel.X}}
		switch {
		case len(c.Args) == 1 && sel.Sel.Name == "Match":
			r.report(c, nil, caps, "", "$re.MatchString($s)")
		case len(c.Args) == 1 && sel.Sel.Name == "FindIndex":
			r.report(c, nil, caps, "", "$re.FindStringIndex($s)")
		case len(c.Args) == 2 && sel.Sel.Name == "FindAllIndex":
			r.report(c, nil, append(caps, capture{"n", c.Args[1]}), "", "$re.FindAllStringIndex($s, $n)")
		}
	}
}

func (r *rgRun) pointerTo(x ast.Expr, pkg, name string) bool {
	ptr, ok := r.typeOf(x).(*types.Pointer)
	if !ok {
		return false
	}
	typ, ok := ptr.Elem().(*types.Named)
	return ok && typ.Obj().Pkg() != nil && typ.Obj().Pkg().Path() == pkg && typ.Obj().Name() == name
}

func checkZeroByteRepeat(r *rgRun, n ast.Node) {
	c, ok := r.pkgCall(n, "bytes", "Repeat", 2)
	if !ok {
		return
	}
	lit, ok := c.Args[0].(*ast.CompositeLit)
	if !ok || !sliceOf(lit.Type, "byte") || len(lit.Elts) != 1 {
		return
	}
	if isIntLit(lit.Elts[0], 0) {
		r.report(n, nil, []capture{{"x", c.Args[1]}}, "avoid bytes.Repeat([]byte{0}, $x); consider using make([]byte, $x) instead", "make([]byte, $x)")
	} else if r.isZeroInt(lit.Elts[0]) {
		r.report(n, nil, []capture{{"n", c.Args[1]}}, "avoid bytes.Repeat with a const 0; use make([]byte, $n) instead", "make([]byte, $n)")
	}
}

func (r *rgRun) hasMethod(x ast.Expr, name string, arg, result types.Type) bool {
	obj, _, _ := types.LookupFieldOrMethod(r.typeOf(x), false, nil, name)
	fn, ok := obj.(*types.Func)
	if !ok {
		return false
	}
	sig := fn.Signature()
	if sig.Variadic() || sig.Params().Len() != 1 || !types.Identical(sig.Params().At(0).Type(), arg) {
		return false
	}
	results := sig.Results()
	if result == nil {
		return results.Len() == 1 && types.Identical(results.At(0).Type(), types.Universe.Lookup("error").Type())
	}
	return results.Len() == 2 && types.Identical(results.At(0).Type(), result) && types.Identical(results.At(1).Type(), types.Universe.Lookup("error").Type())
}

func checkPreferWriteByte(r *rgRun, n ast.Node) {
	c, ok := call2(n, 1)
	if !ok {
		return
	}
	s, ok := selectorOf(c.Fun, "WriteRune")
	if !ok {
		return
	}
	v := r.pass.TypesInfo.Types[c.Args[0]].Value
	if v != nil && v.Kind() == constant.Int && constant.Compare(v, token.LSS, constant.MakeInt64(128)) && r.hasMethod(s.X, "WriteByte", types.Typ[types.Byte], nil) {
		r.report(c, nil, []capture{{"c", c.Args[0]}, {"w", s.X}}, "consider writing single byte rune $c with $w.WriteByte($c)", "")
	}
}

func (r *rgRun) sliceType(x ast.Expr, elem types.BasicKind) bool {
	t, ok := r.typeOf(x).(*types.Slice)
	return ok && types.Identical(t.Elem(), types.Typ[elem])
}
