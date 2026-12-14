package gocritic

import (
	"go/ast"
	"go/types"

	"github.com/go-toolsmith/astcast"
)

func newSqlQuery(ctx *context) walker {
	c := &sqlQueryChecker{ctx: ctx}
	return ctx.statements(nil, c.visitStmt, (*ast.AssignStmt)(nil))
}

type sqlQueryChecker struct {
	ctx *context
}

func (c *sqlQueryChecker) visitStmt(stmt ast.Stmt) {
	assign := astcast.ToAssignStmt(stmt)
	if len(assign.Lhs) != 2 {
		return
	}
	if len(assign.Rhs) != 1 {
		return
	}

	if id, ok := assign.Lhs[0].(*ast.Ident); ok && id.Name != "_" {
		return
	}

	call := astcast.ToCallExpr(assign.Rhs[0])
	funcExpr := astcast.ToSelectorExpr(call.Fun)
	if !c.funcIsQuery(funcExpr) {
		return
	}

	if c.typeHasExecMethod(c.ctx.typeOf(funcExpr.X)) {
		c.warnAndSuggestExec(funcExpr)
	} else {
		c.warnRowsIgnored(funcExpr)
	}
}

func (c *sqlQueryChecker) funcIsQuery(funcExpr *ast.SelectorExpr) bool {
	if funcExpr.Sel == nil {
		return false
	}
	switch funcExpr.Sel.Name {
	case "Query", "QueryContext":

	case "Queryx", "QueryxContext":

	default:
		return false
	}

	typ, ok := c.ctx.typeOf(funcExpr).Underlying().(*types.Signature)
	if !ok || typ.Results() == nil || typ.Results().Len() != 2 {
		return false
	}
	if !c.typeIsRowsLike(typ.Results().At(0).Type()) {
		return false
	}

	return true
}

func (c *sqlQueryChecker) typeIsRowsLike(typ types.Type) bool {
	switch typ := typ.(type) {
	case *types.Pointer:
		return c.typeIsRowsLike(typ.Elem())
	case *types.Named:
		return typ.Obj().Name() == "Rows"
	default:
		return false
	}
}

func (c *sqlQueryChecker) funcIsExec(fn *types.Func) bool {
	if fn.Name() != "Exec" {
		return false
	}

	sig := fn.Type().(*types.Signature)
	if sig.Results() == nil || sig.Results().Len() != 2 {
		return false
	}

	params := sig.Params()
	if params == nil || params.Len() == 0 {
		return false
	}
	if typ, ok := params.At(0).Type().(*types.Basic); !ok || typ.Kind() != types.String {
		return false
	}

	return true
}

func (c *sqlQueryChecker) typeHasExecMethod(typ types.Type) bool {
	switch typ := typ.(type) {
	case *types.Struct:
		for i := 0; i < typ.NumFields(); i++ {
			if c.typeHasExecMethod(typ.Field(i).Type()) {
				return true
			}
		}
	case *types.Alias:
		switch typ := typ.Underlying().(type) {
		case *types.Interface:
			return c.typeHasExecMethod(typ)
		default:

		}
	case *types.Interface:
		for i := 0; i < typ.NumMethods(); i++ {
			if c.funcIsExec(typ.Method(i)) {
				return true
			}
		}
	case *types.Pointer:
		return c.typeHasExecMethod(typ.Elem())
	case *types.Named:
		for i := 0; i < typ.NumMethods(); i++ {
			if c.funcIsExec(typ.Method(i)) {
				return true
			}
		}
		switch ut := typ.Underlying().(type) {
		case *types.Interface:
			return c.typeHasExecMethod(ut)
		case *types.Struct:

			for i := 0; i < ut.NumFields(); i++ {
				field := ut.Field(i)
				if !field.Embedded() {
					continue
				}
				if c.typeHasExecMethod(field.Type()) {
					return true
				}
			}
		}
	}

	return false
}

func (c *sqlQueryChecker) warnAndSuggestExec(funcExpr *ast.SelectorExpr) {
	c.ctx.report(funcExpr, "use %s.Exec() if returned result is not needed", funcExpr.X)
}

func (c *sqlQueryChecker) warnRowsIgnored(funcExpr *ast.SelectorExpr) {
	c.ctx.report(funcExpr, "ignoring Query() rows result may lead to a connection leak")
}
