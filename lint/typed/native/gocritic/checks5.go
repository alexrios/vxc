package gocritic

import (
	"go/ast"
	"go/token"
	"go/types"
	"strconv"
	"strings"
	"unicode"

	"github.com/go-critic/go-critic/linter"
	"github.com/go-toolsmith/astcast"
	"github.com/go-toolsmith/astcopy"
	"github.com/go-toolsmith/astequal"
	"github.com/go-toolsmith/astfmt"
	"github.com/go-toolsmith/typep"
)

type appendCombine struct {
	funcBodies
	c *context
}

func newAppendCombine(c *context) walker { return stmtListWalker{&appendCombine{c: c}} }

func (v *appendCombine) visitStmtList(_ ast.Node, list []ast.Stmt) {
	var cause ast.Node
	var slice ast.Expr
	chain := 0
	flush := func() {
		if chain > 1 {
			v.c.report(cause, "can combine chain of %d appends into one", chain)
		}
		chain = 0
		slice = nil
	}
	for _, stmt := range list {
		call := v.matchAppend(stmt, slice)
		if call == nil {
			flush()
			continue
		}
		if chain == 0 {
			chain = 1
			slice = call.Args[0]
			cause = stmt
		} else {
			chain++
		}
	}
	flush()
}

func (v *appendCombine) matchAppend(stmt ast.Stmt, slice ast.Expr) *ast.CallExpr {
	assign := astcast.ToAssignStmt(stmt)
	if len(assign.Lhs) != 1 || len(assign.Rhs) != 1 {
		return nil
	}
	call, ok := assign.Rhs[0].(*ast.CallExpr)
	if !ok || qualifiedName(call.Fun) != "append" || call.Ellipsis != token.NoPos || !astequal.Expr(assign.Lhs[0], call.Args[0]) {
		return nil
	}
	if slice == nil || astequal.Expr(slice, call.Args[0]) {
		return call
	}
	return nil
}

type sloppyReassign struct {
	funcBodies
	c *context
}

func newSloppyReassign(c *context) walker { return stmtWalker{&sloppyReassign{c: c}} }

func (v *sloppyReassign) visitStmt(stmt ast.Stmt) bool {
	ifStmt := astcast.ToIfStmt(stmt)
	assign := astcast.ToAssignStmt(ifStmt.Init)
	if assign.Tok != token.ASSIGN {
		return false
	}
	if len(assign.Lhs) != 1 || len(assign.Rhs) != 1 {
		return false
	}
	body := ifStmt.Body.List
	if len(body) != 1 {
		return false
	}
	reAssigned := astcast.ToIdent(assign.Lhs[0])
	if reAssigned.Name == "" {
		return false
	}
	eqToNil := &ast.BinaryExpr{Op: token.NEQ, X: reAssigned, Y: &ast.Ident{Name: "nil"}}
	if !astequal.Expr(ifStmt.Cond, eqToNil) {
		return false
	}
	for _, res := range astcast.ToReturnStmt(body[0]).Results {
		if astequal.Expr(reAssigned, res) {
			suggest := astcopy.AssignStmt(assign)
			suggest.Tok = token.DEFINE
			v.c.report(assign, "re-assignment to `%s` can be replaced with `%s`", reAssigned.Name, suggest)
			break
		}
	}
	return false
}

type deferInLoop struct{ c *context }

func newDeferInLoop(c *context) walker { return funcDeclWalker{&deferInLoop{c: c}} }

func (v *deferInLoop) visitFuncDecl(fn *ast.FuncDecl) {
	ast.Inspect(fn.Body, func(n ast.Node) bool { return v.traverse(n, false) })
}

func (v *deferInLoop) traverse(cur ast.Node, inFor bool) bool {
	switch n := cur.(type) {
	case *ast.DeferStmt:
		if inFor {
			v.c.report(n, "Possible resource leak, 'defer' is called in the 'for' loop")
		}
	case *ast.RangeStmt, *ast.ForStmt:
		if !inFor {
			ast.Inspect(cur, func(x ast.Node) bool { return v.traverse(x, true) })
			return false
		}
	case *ast.FuncLit:
		ast.Inspect(n.Body, func(x ast.Node) bool { return v.traverse(x, false) })
		return false
	case nil:
		return false
	}
	return true
}

type dupImport struct{ c *context }

func newDupImport(c *context) walker { return &dupImport{c: c} }

func (v *dupImport) walkFile(f *ast.File) {
	imports := make(map[string][]*ast.ImportSpec)
	var order []string
	for _, spec := range f.Imports {
		pkg := spec.Path.Value
		if _, ok := imports[pkg]; !ok {
			order = append(order, pkg)
		}
		imports[pkg] = append(imports[pkg], spec)
	}
	for _, pkg := range order {
		if list := imports[pkg]; len(list) > 1 {
			v.warn(list)
		}
	}
}

func (v *dupImport) warn(list []*ast.ImportSpec) {
	msg := "package is imported " + strconv.Itoa(len(list)) + " times under different aliases on lines"
	for idx, spec := range list {
		switch {
		case idx == len(list)-1:
			msg += " and"
		case idx > 0:
			msg += ","
		}
		msg += " " + strconv.Itoa(v.c.fset.Position(spec.Pos()).Line)
	}
	for _, spec := range list {
		v.c.warn(Warning{Pos: spec.Pos(), Text: msg})
	}
}

type dupOption struct {
	funcBodies
	c *context
}

func newDupOption(c *context) walker { return exprWalker{&dupOption{c: c}} }

func (v *dupOption) visitExpr(expr ast.Expr) bool {
	call := astcast.ToCallExpr(expr)
	args, argType := v.variadicArgs(call)
	if len(args) == 0 || !isOptionType(argType) {
		return false
	}
	seen := make(map[string]bool)
	for _, arg := range args {
		code := astfmt.Sprint(arg)
		if seen[code] {
			v.c.report(arg, "function argument `%s` is duplicated", arg)
			continue
		}
		seen[code] = true
	}
	return false
}

func (v *dupOption) variadicArgs(call *ast.CallExpr) ([]ast.Expr, types.Type) {
	if len(call.Args) == 0 || call.Ellipsis != token.NoPos {
		return nil, nil
	}
	sign, ok := v.c.typeOf(call.Fun).(*types.Signature)
	if !ok || !sign.Variadic() {
		return nil, nil
	}
	last := sign.Params().Len() - 1
	sliceType, ok := sign.Params().At(last).Type().(*types.Slice)
	if !ok || last > len(call.Args) {
		return nil, nil
	}
	return call.Args[last:], sliceType.Elem()
}

func isOptionType(typ types.Type) bool {
	if typ == nil {
		return false
	}
	sign, ok := typ.Underlying().(*types.Signature)
	return ok && sign.Params().Len() != 0
}

type emptyFallthrough struct {
	funcBodies
	c *context
}

func newEmptyFallthrough(c *context) walker { return stmtWalker{&emptyFallthrough{c: c}} }

func (v *emptyFallthrough) visitStmt(stmt ast.Stmt) bool {
	ss, ok := stmt.(*ast.SwitchStmt)
	if !ok {
		return false
	}
	prevCaseDefault := false
	for i := len(ss.Body.List) - 1; i >= 0; i-- {
		cc, ok := ss.Body.List[i].(*ast.CaseClause)
		if !ok {
			continue
		}
		warn := false
		if len(cc.Body) == 1 {
			if bs, ok := cc.Body[0].(*ast.BranchStmt); ok && bs.Tok == token.FALLTHROUGH {
				warn = true
				if prevCaseDefault {
					v.c.report(bs, "remove empty case containing only fallthrough to default case")
				} else if cc.List != nil {
					v.c.report(bs, "replace empty case containing only fallthrough with expression list")
				}
			}
		}
		if !warn {
			prevCaseDefault = cc.List == nil
		}
	}
	return false
}

type evalOrder struct {
	funcBodies
	c *context
}

func newEvalOrder(c *context) walker { return stmtWalker{&evalOrder{c: c}} }

func (v *evalOrder) visitStmt(stmt ast.Stmt) bool {
	ret := astcast.ToReturnStmt(stmt)
	if len(ret.Results) < 2 {
		return false
	}
	addrTake := &ast.UnaryExpr{Op: token.AND}
	for _, res := range ret.Results {
		id, ok := res.(*ast.Ident)
		if !ok {
			continue
		}
		addrTake.X = id
		for _, res := range ret.Results {
			call, ok := res.(*ast.CallExpr)
			if !ok {
				continue
			}
			if sel, ok := call.Fun.(*ast.SelectorExpr); ok && astequal.Node(sel.X, id) && v.hasPtrRecv(sel.Sel) {
				v.warn(call)
			}
			if containsNode(call, func(n ast.Node) bool { return astequal.Node(addrTake, n) }) {
				v.warn(call)
			}
		}
	}
	return false
}

func (v *evalOrder) hasPtrRecv(fn *ast.Ident) bool {
	sig, ok := v.c.typeOf(fn).(*types.Signature)
	return ok && typep.IsPointer(sig.Recv().Type())
}

func (v *evalOrder) warn(call *ast.CallExpr) {
	v.c.report(call, "may want to evaluate %s before the return statement", call)
}

type filepathJoin struct {
	funcBodies
	c *context
}

func newFilepathJoin(c *context) walker { return exprWalker{&filepathJoin{c: c}} }

func (v *filepathJoin) visitExpr(expr ast.Expr) bool {
	call := astcast.ToCallExpr(expr)
	if qualifiedName(call.Fun) != "filepath.Join" {
		return false
	}
	for _, arg := range call.Args {
		if lit, ok := arg.(*ast.BasicLit); ok && strings.ContainsAny(lit.Value, `/\`) {
			v.c.report(lit, "%s contains a path separator", lit)
		}
	}
	return false
}

type hexLiteral struct {
	funcBodies
	c *context
}

func newHexLiteral(c *context) walker { return exprWalker{&hexLiteral{c: c}} }

func (v *hexLiteral) visitExpr(expr ast.Expr) bool {
	lit := astcast.ToBasicLit(expr)
	if lit.Kind != token.INT || len(lit.Value) < 3 {
		return false
	}
	if strings.HasPrefix(lit.Value, "0X") {
		suggest := "0x" + lit.Value[len("0X"):]
		v.c.report(lit, "prefer 0x over 0X, s/%s/%s/", lit.Value, suggest)
		return false
	}
	digits := lit.Value[len("0x"):]
	if strings.ToLower(digits) != digits && strings.ToUpper(digits) != digits {
		v.c.report(lit, "don't mix hex literal letter digits casing")
	}
	return false
}

type octalLiteral struct {
	funcBodies
	c *context
}

func newOctalLiteral(c *context) walker { return exprWalker{&octalLiteral{c: c}} }

func (v *octalLiteral) visitExpr(expr ast.Expr) bool {
	if !v.c.goVersion.GreaterOrEqual(linter.GoVersion{Major: 1, Minor: 13}) {
		return false
	}
	lit := astcast.ToBasicLit(expr)
	if lit.Kind != token.INT || !strings.HasPrefix(lit.Value, "0") || len(lit.Value) == 1 {
		return false
	}
	if unicode.IsDigit(rune(lit.Value[1])) {
		v.c.report(lit, "use new octal literal style, 0o%s", lit.Value[len("0"):])
	}
	return false
}
