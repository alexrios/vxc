package perf

import (
	"go/ast"
	"go/token"
	"go/types"
	"strconv"
)

func (w *walker) finish(ed *editor) string {
	out, ok := ed.result()
	if !ok {
		return ""
	}
	return unifiedDiff(w.u.rel, string(w.u.src), out)
}

func (rs *resolver) onlyMethodCalls(root ast.Node, obj types.Object, def *ast.Ident, allowed func(string) bool) bool {
	total, good := 0, 0
	ast.Inspect(root, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.Ident:
			if n != def && rs.object(n) == obj {
				total++
			}
		case *ast.CallExpr:
			if sel, ok := n.Fun.(*ast.SelectorExpr); ok {
				if x, ok := sel.X.(*ast.Ident); ok && x != def && rs.object(x) == obj && allowed(sel.Sel.Name) {
					good++
				}
			}
		}
		return true
	})
	return total == good
}

func (rs *resolver) hasUses(root ast.Node, obj types.Object, def *ast.Ident) bool {
	found := false
	ast.Inspect(root, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && id != def && rs.object(id) == obj {
			found = true
		}
		return !found
	})
	return found
}

func (w *walker) hoistPatch(c *ast.CallExpr) string {
	n := len(w.stack)
	if n < 2 {
		return ""
	}
	as, ok := w.stack[n-1].(*ast.AssignStmt)
	block, ok2 := w.stack[n-2].(*ast.BlockStmt)
	if !ok || !ok2 || as.Tok != token.DEFINE || len(as.Lhs) != 1 || len(as.Rhs) != 1 || as.Rhs[0] != ast.Expr(c) {
		return ""
	}
	id, ok := as.Lhs[0].(*ast.Ident)
	if !ok || id.Name == "_" || w.u.resolver().object(id) == nil || w.s.declares(id.Name) {
		return ""
	}
	if !w.u.resolver().hasUses(block, w.u.resolver().object(id), id) || !w.u.resolver().onlyMethodCalls(block, w.u.resolver().object(id), id, func(m string) bool { return m != "Longest" }) {
		return ""
	}
	ed := &editor{u: w.u}
	ed.deleteLines(as.Pos(), as.End())
	decls := ed.importDecls()
	if len(decls) == 0 {
		return ""
	}
	last := decls[len(decls)-1]
	ed.insertAt(ed.nextLineStart(w.u.off(last.End())), "\nvar "+id.Name+" = "+w.u.text(c.Pos(), c.End())+"\n")
	return w.finish(ed)
}

func (w *walker) literalPatch(c *ast.CallExpr, lr litRe) string {
	ed := &editor{u: w.u}
	name := "strings"
	if lr.kind != litEqual {
		var ok bool
		if name, ok = ed.ensureImport("strings", "strings"); !ok {
			return ""
		}
	}
	arg := w.u.text(c.Args[0].Pos(), c.Args[0].End())
	lit := strconv.Quote(lr.lit)
	var expr string
	switch lr.kind {
	case litContains:
		expr = name + ".Contains(" + arg + ", " + lit + ")"
	case litPrefix:
		expr = name + ".HasPrefix(" + arg + ", " + lit + ")"
	case litSuffix:
		expr = name + ".HasSuffix(" + arg + ", " + lit + ")"
	default:
		expr = "(" + arg + " == " + lit + ")"
	}
	ed.replace(c.Pos(), c.End(), expr)
	ed.dropImportIfUnused("regexp")
	return w.finish(ed)
}

func (w *walker) walkCall(c *ast.CallExpr) {
	patch := w.walkPatch(c)
	w.add(ruleWalkLstat, c.Pos(), ruleWalkLstat.message, ruleWalkLstat.hint, patch)
}

func (w *walker) walkPatch(c *ast.CallExpr) string {
	if len(c.Args) != 2 {
		return ""
	}
	fl, ok := c.Args[1].(*ast.FuncLit)
	if !ok {
		return ""
	}
	field, idx := secondParam(fl.Type.Params)
	if field == nil || idx != 3 || len(field.Names) > 1 {
		return ""
	}
	sel, ok := field.Type.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "FileInfo" {
		return ""
	}
	pkg, ok := sel.X.(*ast.Ident)
	if !ok || w.u.resolver().object(pkg) != nil || (pkg.Name != w.u.importName("os") && pkg.Name != w.u.importName("io/fs")) {
		return ""
	}
	if len(field.Names) == 1 && field.Names[0].Name != "_" {
		obj := w.u.resolver().object(field.Names[0])
		if obj == nil || (w.u.resolver().hasUses(fl.Body, obj, field.Names[0]) && !w.u.resolver().onlyMethodCalls(fl.Body, obj, field.Names[0], func(m string) bool { return m == "Name" || m == "IsDir" })) {
			return ""
		}
	}
	ed := &editor{u: w.u}
	fsName, ok := ed.ensureImport("io/fs", "fs")
	if !ok {
		return ""
	}
	walkSel := c.Fun.(*ast.SelectorExpr)
	ed.replace(walkSel.Sel.Pos(), walkSel.Sel.End(), "WalkDir")
	ed.replace(field.Type.Pos(), field.Type.End(), fsName+".DirEntry")
	if pkg.Name == w.u.importName("os") && pkg.Name != w.u.importName("io/fs") {
		ed.dropImportIfUnused("os")
	}
	return w.finish(ed)
}

func secondParam(params *ast.FieldList) (*ast.Field, int) {
	total := 0
	var second *ast.Field
	for _, f := range params.List {
		k := max(len(f.Names), 1)
		if total < 2 && total+k >= 2 {
			second = f
		}
		total += k
	}
	if second == nil {
		return nil, total
	}
	return second, total
}
