package gocritic

import (
	"go/ast"
	"go/token"
	"go/types"

	"github.com/go-toolsmith/astequal"
	"github.com/go-toolsmith/astp"
	"golang.org/x/tools/go/ast/astutil"
)

type typeSwitchVar struct {
	funcBodies
	c     *context
	count int
}

func newTypeSwitchVar(c *context) walker { return stmtWalker{&typeSwitchVar{c: c}} }

func (v *typeSwitchVar) visitStmt(stmt ast.Stmt) bool {
	if root, ok := stmt.(*ast.TypeSwitchStmt); ok {
		v.count = 0
		v.check(root)
	}
	return false
}

func (v *typeSwitchVar) check(root *ast.TypeSwitchStmt) {
	if astp.IsAssignStmt(root.Assign) {
		return
	}
	expr := root.Assign.(*ast.ExprStmt).X.(*ast.TypeAssertExpr).X
	object := v.c.info.ObjectOf(identOf(expr))
	if object == nil {
		return
	}
	for _, clause := range root.Body.List {
		clause := clause.(*ast.CaseClause)
		if len(clause.List) != 1 {
			continue
		}
		assert1 := ast.TypeAssertExpr{X: expr, Type: clause.List[0]}
		for _, stmt := range clause.Body {
			assert2 := findNode(stmt, func(x ast.Node) bool { return astequal.Node(&assert1, x) })
			if object == v.c.info.ObjectOf(identOf(assert2)) {
				v.count++
				break
			}
		}
	}
	if v.count > 0 {
		msg := "case"
		if v.count > 1 {
			msg = "cases"
		}
		v.c.report(root, "%d "+msg+" can benefit from type switch with assignment", v.count)
	}
}

type ifElseChain struct {
	c       *context
	visited map[*ast.IfStmt]bool
}

func newIfElseChain(c *context) walker { return stmtWalker{&ifElseChain{c: c}} }

func (v *ifElseChain) enterFunc(fn *ast.FuncDecl) bool {
	if fn.Body == nil {
		return false
	}
	v.visited = make(map[*ast.IfStmt]bool)
	return true
}

func (v *ifElseChain) visitStmt(stmt ast.Stmt) bool {
	if stmt, ok := stmt.(*ast.IfStmt); ok && !v.visited[stmt] {
		if v.countIfElse(stmt) >= v.c.params.Int("minThreshold") {
			v.c.report(stmt, "rewrite if-else to switch statement")
		}
	}
	return false
}

func (v *ifElseChain) countIfElse(stmt *ast.IfStmt) int {
	count := 0
	for {
		if stmt.Init != nil {
			return 0
		}
		switch e := stmt.Else.(type) {
		case *ast.IfStmt:
			stmt = e
			count++
			v.visited[e] = true
		case *ast.BlockStmt:
			return count + 1
		default:
			return count
		}
	}
}

type elseif struct {
	funcBodies
	c *context
}

func newElseif(c *context) walker { return stmtWalker{&elseif{c: c}} }

func (v *elseif) visitStmt(stmt ast.Stmt) bool {
	ifStmt, ok := stmt.(*ast.IfStmt)
	if !ok {
		return false
	}
	elseBody, ok := ifStmt.Else.(*ast.BlockStmt)
	if !ok || len(elseBody.List) != 1 {
		return false
	}
	innerIfStmt, ok := elseBody.List[0].(*ast.IfStmt)
	if !ok {
		return false
	}
	balanced := len(ifStmt.Body.List) == 1 && astp.IsIfStmt(ifStmt.Body.List[0])
	if balanced && v.c.params.Bool("skipBalanced") {
		return false
	}
	if innerIfStmt.Else != nil || innerIfStmt.Init != nil {
		return false
	}
	v.c.report(ifStmt.Else, "can replace 'else {if cond {}}' with 'else if cond {}'")
	return false
}

type singleCaseSwitch struct {
	funcBodies
	c *context
}

func newSingleCaseSwitch(c *context) walker { return stmtWalker{&singleCaseSwitch{c: c}} }

func (v *singleCaseSwitch) visitStmt(stmt ast.Stmt) bool {
	switch stmt := stmt.(type) {
	case *ast.SwitchStmt:
		v.check(stmt, stmt.Body)
	case *ast.TypeSwitchStmt:
		v.check(stmt, stmt.Body)
	}
	return false
}

func (v *singleCaseSwitch) check(stmt ast.Stmt, body *ast.BlockStmt) {
	if len(body.List) != 1 {
		return
	}
	cc := body.List[0].(*ast.CaseClause)
	if hasBreak(cc) {
		return
	}
	switch {
	case cc.List == nil:
		v.c.report(stmt, "found switch with default case only")
	case len(cc.List) == 1:
		v.c.report(stmt, "should rewrite switch statement to if statement")
	}
}

func hasBreak(stmt ast.Stmt) bool {
	found := false
	astutil.Apply(stmt, func(cur *astutil.Cursor) bool {
		switch n := cur.Node().(type) {
		case *ast.BranchStmt:
			if n.Tok == token.BREAK {
				found = true
			}
		case *ast.ForStmt, *ast.RangeStmt, *ast.SelectStmt, *ast.SwitchStmt:
			return false
		}
		return true
	}, nil)
	return found
}

type defaultCaseOrder struct {
	funcBodies
	c *context
}

func newDefaultCaseOrder(c *context) walker { return stmtWalker{&defaultCaseOrder{c: c}} }

func (v *defaultCaseOrder) visitStmt(stmt ast.Stmt) bool {
	swtch, ok := stmt.(*ast.SwitchStmt)
	if !ok {
		return false
	}
	for i, stmt := range swtch.Body.List {
		if caseStmt, ok := stmt.(*ast.CaseClause); ok && caseStmt.List == nil && i != 0 && i != len(swtch.Body.List)-1 {
			v.c.report(caseStmt, "consider to make `default` case as first or as last case")
		}
	}
	return false
}

type appendAssign struct {
	funcBodies
	c *context
}

func newAppendAssign(c *context) walker { return stmtWalker{&appendAssign{c: c}} }

func (v *appendAssign) visitStmt(stmt ast.Stmt) bool {
	assign, ok := stmt.(*ast.AssignStmt)
	if !ok || (assign.Tok != token.ASSIGN && assign.Tok != token.DEFINE) || len(assign.Lhs) != len(assign.Rhs) {
		return false
	}
	for i, rhs := range assign.Rhs {
		call, ok := rhs.(*ast.CallExpr)
		if !ok || qualifiedName(call.Fun) != "append" {
			continue
		}
		v.check(assign.Lhs[i], call)
	}
	return false
}

func (v *appendAssign) check(x ast.Expr, call *ast.CallExpr) {
	if call.Ellipsis != token.NoPos {
		for _, arg := range call.Args[1:] {
			y := arg
			if arg, ok := arg.(*ast.SliceExpr); ok {
				y = arg.X
			}
			if astequal.Expr(x, y) {
				return
			}
		}
	}
	switch x := x.(type) {
	case *ast.Ident:
		if x.Name == "_" {
			return
		}
	case *ast.IndexExpr:
		if !astp.IsIndexExpr(call.Args[0]) {
			return
		}
	}
	switch y := call.Args[0].(type) {
	case *ast.SliceExpr:
		if _, ok := v.c.typeOf(y.X).(*types.Array); ok {
			return
		}
		v.match(call, x, y.X)
	case *ast.IndexExpr, *ast.Ident, *ast.SelectorExpr:
		v.match(call, x, y)
	}
}

func (v *appendAssign) match(cause ast.Node, x, y ast.Expr) {
	if !astequal.Expr(x, ast.Unparen(y)) {
		v.c.report(cause, "append result not assigned to the same slice")
	}
}

type caseOrder struct {
	funcBodies
	c *context
}

func newCaseOrder(c *context) walker { return stmtWalker{&caseOrder{c: c}} }

func (v *caseOrder) visitStmt(stmt ast.Stmt) bool {
	if s, ok := stmt.(*ast.TypeSwitchStmt); ok {
		v.checkTypeSwitch(s)
	}
	return false
}

func (v *caseOrder) checkTypeSwitch(s *ast.TypeSwitchStmt) {
	type ifaceType struct {
		node ast.Node
		typ  *types.Interface
	}
	var ifaces []ifaceType
	for _, cc := range s.Body.List {
		cc := cc.(*ast.CaseClause)
		for _, x := range cc.List {
			typ := v.c.typeOf(x)
			if typ == types.Typ[types.Invalid] {
				v.c.report(cc, "type is not defined %s", x)
				return
			}
			for _, iface := range ifaces {
				if types.Implements(typ, iface.typ) {
					v.c.report(cc, "case %s must go before the %s case", x, iface.node)
					break
				}
			}
			if iface, ok := typ.Underlying().(*types.Interface); ok {
				ifaces = append(ifaces, ifaceType{node: x, typ: iface})
			}
		}
	}
}

type dupBranchBody struct {
	funcBodies
	c *context
}

func newDupBranchBody(c *context) walker { return stmtWalker{&dupBranchBody{c: c}} }

func (v *dupBranchBody) visitStmt(stmt ast.Stmt) bool {
	if stmt, ok := stmt.(*ast.IfStmt); ok {
		if elseBody, ok := stmt.Else.(*ast.BlockStmt); ok && astequal.Stmt(stmt.Body, elseBody) {
			v.c.report(stmt, "both branches in if statement have same body")
		}
	}
	return false
}

type dupCase struct {
	funcBodies
	c   *context
	set astSet
}

func newDupCase(c *context) walker { return stmtWalker{&dupCase{c: c}} }

func (v *dupCase) visitStmt(stmt ast.Stmt) bool {
	switch stmt := stmt.(type) {
	case *ast.SwitchStmt:
		v.set.clear()
		for i := range stmt.Body.List {
			for _, x := range stmt.Body.List[i].(*ast.CaseClause).List {
				if !v.set.insert(x) {
					v.c.report(x, "'case %s' is duplicated", x)
				}
			}
		}
	case *ast.SelectStmt:
		v.set.clear()
		for i := range stmt.Body.List {
			x := stmt.Body.List[i].(*ast.CommClause).Comm
			if !v.set.insert(x) {
				v.c.report(x, "'case %s' is duplicated", x)
			}
		}
	}
	return false
}
