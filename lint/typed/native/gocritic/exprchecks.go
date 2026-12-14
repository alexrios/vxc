package gocritic

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"strings"
	"sync"

	"github.com/go-toolsmith/astcast"
	"github.com/go-toolsmith/astequal"
	"github.com/go-toolsmith/astp"
	"github.com/go-toolsmith/typep"
)

var dupSubExprOps = sync.OnceValue(func() map[token.Token]bool {
	return map[token.Token]bool{
		token.LOR: false, token.LAND: false, token.OR: false, token.AND: false, token.XOR: false, token.LSS: false,
		token.GTR: false, token.AND_NOT: false, token.REM: false,
		token.EQL: true, token.NEQ: true, token.LEQ: true, token.GEQ: true, token.QUO: true, token.SUB: true,
	}
})

type dupSubExpr struct {
	funcBodies
	c *context
}

func newDupSubExpr(c *context) walker { return exprWalker{&dupSubExpr{c: c}} }

func (v *dupSubExpr) visitExpr(expr ast.Expr) bool {
	bin, ok := expr.(*ast.BinaryExpr)
	if !ok {
		return false
	}
	float, tracked := dupSubExprOps()[bin.Op]
	if !tracked {
		return false
	}
	if v.resultIsFloat(bin.X) && float {
		return false
	}
	if typep.SideEffectFree(v.c.info, bin) && astequal.Expr(bin.X, bin.Y) {
		v.c.report(bin, "suspicious identical LHS and RHS for `%s` operator", bin.Op)
	}
	return false
}

func (v *dupSubExpr) resultIsFloat(expr ast.Expr) bool {
	typ, ok := v.c.typeOf(expr).(*types.Basic)
	return ok && typ.Info()&types.IsFloat != 0
}

type mapKey struct {
	funcBodies
	c   *context
	set astSet
}

func newMapKey(c *context) walker { return exprWalker{&mapKey{c: c}} }

func (v *mapKey) visitExpr(expr ast.Expr) bool {
	lit := astcast.ToCompositeLit(expr)
	if len(lit.Elts) < 2 {
		return false
	}
	typ, ok := v.c.typeOf(lit).Underlying().(*types.Map)
	if !ok || !typep.HasStringKind(typ.Key().Underlying()) {
		return false
	}
	v.checkWhitespace(lit)
	v.checkDuplicates(lit)
	return false
}

func (v *mapKey) checkDuplicates(lit *ast.CompositeLit) {
	v.set.clear()
	for _, elt := range lit.Elts {
		kv := astcast.ToKeyValueExpr(elt)
		if astp.IsBasicLit(kv.Key) || !typep.SideEffectFree(v.c.info, kv.Key) {
			continue
		}
		if !v.set.insert(kv.Key) {
			v.c.report(kv.Key, "suspicious duplicate %s key", kv.Key)
		}
	}
}

func (v *mapKey) checkWhitespace(lit *ast.CompositeLit) {
	var whitespaceKey ast.Node
	for _, elt := range lit.Elts {
		key := astcast.ToBasicLit(astcast.ToKeyValueExpr(elt).Key)
		if len(key.Value) < len(`" "`) {
			continue
		}
		s := key.Value[len(`"`) : len(key.Value)-len(`"`)]
		if !strings.Contains(s, " ") {
			continue
		}
		if whitespaceKey != nil || s == " " {
			return
		}
		bad := strings.HasPrefix(s, " ") && !strings.HasPrefix(s, "  ") ||
			strings.HasSuffix(s, " ") && !strings.HasSuffix(s, "  ")
		if !bad {
			return
		}
		whitespaceKey = key
	}
	if whitespaceKey != nil {
		v.c.report(whitespaceKey, "suspicious whitespace in %s key", whitespaceKey)
	}
}

type newDeref struct {
	funcBodies
	c *context
}

func newNewDeref(c *context) walker { return exprWalker{&newDeref{c: c}} }

func (v *newDeref) visitExpr(expr ast.Expr) bool {
	deref := astcast.ToStarExpr(expr)
	call := astcast.ToCallExpr(deref.X)
	if astcast.ToIdent(call.Fun).Name != "new" {
		return false
	}
	typ := v.c.typeOf(call.Args[0])
	if _, ok := typ.(*types.TypeParam); ok {
		return false
	}
	if zv := zeroValueOf(ast.Unparen(call.Args[0]), typ); zv != nil {
		v.c.report(expr, "replace `%s` with `%s`", expr, zv)
	}
	return false
}

type underef struct {
	funcBodies
	c *context
}

func newUnderef(c *context) walker { return exprWalker{&underef{c: c}} }

func (v *underef) visitExpr(expr ast.Expr) bool {
	switch n := expr.(type) {
	case *ast.SelectorExpr:
		paren := astcast.ToParenExpr(n.X)
		if v.c.params.Bool("skipRecvDeref") && v.isPtrRecvMethodCall(n.Sel) {
			return false
		}
		if star, ok := paren.X.(*ast.StarExpr); ok && v.checkStar(star) {
			v.c.report(n, "could simplify %s to %s.%s", n, deref(n.X.(*ast.ParenExpr)), n.Sel.Name)
		}
	case *ast.IndexExpr:
		paren := astcast.ToParenExpr(n.X)
		if star, ok := paren.X.(*ast.StarExpr); ok {
			if !v.checkStar(star) {
				return false
			}
			if v.checkArray(star) {
				v.c.report(n, "could simplify %s to %s[%s]", n, deref(n.X.(*ast.ParenExpr)), n.Index)
			}
		}
	}
	return false
}

func (v *underef) isPtrRecvMethodCall(fn *ast.Ident) bool {
	typ, ok := v.c.typeOf(fn).(*types.Signature)
	if ok && typ != nil && typ.Recv() != nil {
		_, ok := typ.Recv().Type().(*types.Pointer)
		return ok
	}
	return false
}

func deref(x *ast.ParenExpr) ast.Expr {
	dereferenced := x.X.(*ast.StarExpr).X
	if astp.IsStarExpr(dereferenced) {
		return &ast.ParenExpr{X: dereferenced}
	}
	return dereferenced
}

func (v *underef) checkStar(expr *ast.StarExpr) bool {
	typ, ok := v.c.typeOf(expr.X).Underlying().(*types.Pointer)
	if !ok {
		return false
	}
	switch typ.Elem().Underlying().(type) {
	case *types.Pointer, *types.Interface:
		return false
	default:
		return true
	}
}

func (v *underef) checkArray(expr *ast.StarExpr) bool {
	typ, ok := v.c.typeOf(expr.X).(*types.Pointer)
	if !ok {
		return false
	}
	_, ok = typ.Elem().(*types.Array)
	return ok
}

type flagName struct {
	funcBodies
	c *context
}

func newFlagName(c *context) walker { return exprWalker{&flagName{c: c}} }

func (v *flagName) visitExpr(expr ast.Expr) bool {
	call := astcast.ToCallExpr(expr)
	called := astcast.ToSelectorExpr(call.Fun)
	obj, ok := v.c.info.ObjectOf(astcast.ToIdent(called.X)).(*types.PkgName)
	if !ok || obj.Imported().Path() != "flag" {
		return false
	}
	switch called.Sel.Name {
	case "Bool", "Duration", "Float64", "String", "Int", "Int64", "Uint", "Uint64":
		v.check(call, call.Args[0])
	case "BoolVar", "DurationVar", "Float64Var", "StringVar", "IntVar", "Int64Var", "UintVar", "Uint64Var":
		v.check(call, call.Args[1])
	}
	return false
}

func (v *flagName) check(call *ast.CallExpr, arg ast.Expr) {
	cv := v.c.info.Types[arg].Value
	if cv == nil {
		return
	}
	name := constant.StringVal(cv)
	switch {
	case name == "":
		v.c.report(call, "empty flag name")
	case strings.HasPrefix(name, "-"):
		v.c.report(call, "flag name %q should not start with a hyphen", name)
	case strings.Contains(name, "="):
		v.c.report(call, "flag name %q should not contain '='", name)
	case strings.Contains(name, " "):
		v.c.report(call, "flag name %q contains whitespace", name)
	}
}

type sloppyTypeAssert struct {
	funcBodies
	c *context
}

func newSloppyTypeAssert(c *context) walker { return exprWalker{&sloppyTypeAssert{c: c}} }

func (v *sloppyTypeAssert) visitExpr(expr ast.Expr) bool {
	assert := astcast.ToTypeAssertExpr(expr)
	if assert.Type == nil {
		return false
	}
	if types.Identical(v.c.typeOf(expr), v.c.typeOf(assert.X)) {
		v.c.report(expr, "type assertion from/to types are identical")
	}
	return false
}

type unlambda struct {
	funcBodies
	c *context
}

func newUnlambda(c *context) walker { return exprWalker{&unlambda{c: c}} }

func (v *unlambda) visitExpr(x ast.Expr) bool {
	fn, ok := x.(*ast.FuncLit)
	if !ok || len(fn.Body.List) != 1 {
		return false
	}
	ret, ok := fn.Body.List[0].(*ast.ReturnStmt)
	if !ok || len(ret.Results) != 1 {
		return false
	}
	result := astcast.ToCallExpr(ret.Results[0])
	callable := qualifiedName(result.Fun)
	if callable == "" || isBuiltin(callable) {
		return false
	}
	hasVars := containsNode(result.Fun, func(n ast.Node) bool {
		id, ok := n.(*ast.Ident)
		if !ok {
			return false
		}
		obj, ok := v.c.info.ObjectOf(id).(*types.Var)
		return ok && !typep.IsStruct(obj.Type().Underlying())
	})
	if hasVars {
		return false
	}
	if !types.Identical(v.c.typeOf(fn), v.c.typeOf(result.Fun)) {
		return false
	}
	n := 0
	for _, params := range fn.Type.Params.List {
		if _, ok := params.Type.(*ast.Ellipsis); ok {
			if result.Ellipsis == token.NoPos {
				return false
			}
			n++
			continue
		}
		for _, id := range params.Names {
			if !astequal.Expr(id, result.Args[n]) {
				return false
			}
			n++
		}
	}
	if lenArgs(result.Args) == n {
		v.c.report(fn, "replace `%s` with `%s`", fn, callable)
	}
	return false
}

func lenArgs(args []ast.Expr) int {
	n := len(args)
	for _, arg := range args {
		if call, ok := arg.(*ast.CallExpr); ok {
			n--
			n += lenArgs(call.Args)
		}
	}
	return n
}
