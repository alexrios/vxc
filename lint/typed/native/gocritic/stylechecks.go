package gocritic

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"github.com/go-toolsmith/astcopy"
	"github.com/go-toolsmith/astequal"
	"github.com/go-toolsmith/astp"
)

type rangeValCopy struct{ c *context }

func newRangeValCopy(c *context) walker { return stmtWalker{&rangeValCopy{c: c}} }

func (v *rangeValCopy) enterFunc(fn *ast.FuncDecl) bool {
	return fn.Body != nil && (!v.c.params.Bool("skipTestFuncs") || !v.c.isUnitTestFunc(fn))
}

func (c *context) isUnitTestFunc(fn *ast.FuncDecl) bool {
	if !strings.HasPrefix(fn.Name.Name, "Test") {
		return false
	}
	sig, ok := c.info.TypeOf(fn.Name).(*types.Signature)
	return ok && sig.Results().Len() == 0 && sig.Params().Len() == 1 && sig.Params().At(0).Type().String() == "*testing.T"
}

func (v *rangeValCopy) visitStmt(stmt ast.Stmt) bool {
	rng, ok := stmt.(*ast.RangeStmt)
	if !ok || rng.Value == nil {
		return false
	}
	typ := v.c.info.TypeOf(rng.Value)
	if typ == nil {
		return false
	}
	if size, ok := v.c.sizeOf(typ); ok && size >= int64(v.c.params.Int("sizeThreshold")) {
		v.c.report(rng, "each iteration copies %d bytes (consider pointers or indexing)", size)
	}
	return false
}

type nestingReduce struct {
	funcBodies
	c *context
}

func newNestingReduce(c *context) walker { return stmtWalker{&nestingReduce{c: c}} }

func (v *nestingReduce) visitStmt(stmt ast.Stmt) bool {
	switch stmt := stmt.(type) {
	case *ast.ForStmt:
		v.checkLoopBody(stmt.Body.List)
	case *ast.RangeStmt:
		v.checkLoopBody(stmt.Body.List)
	}
	return false
}

func (v *nestingReduce) checkLoopBody(body []ast.Stmt) {
	if len(body) != 1 {
		return
	}
	stmt, ok := body[0].(*ast.IfStmt)
	if ok && len(stmt.Body.List) >= v.c.params.Int("bodyWidth") && stmt.Else == nil {
		v.c.report(stmt, "invert if cond, replace body with `continue`, move old body after the statement")
	}
}

type unnecessaryBlock struct {
	funcBodies
	c *context
}

func newUnnecessaryBlock(c *context) walker { return stmtListWalker{&unnecessaryBlock{c: c}} }

func (v *unnecessaryBlock) visitStmtList(x ast.Node, statements []ast.Stmt) {
	if (astp.IsCaseClause(x) || astp.IsCommClause(x)) && len(statements) == 1 {
		if _, ok := statements[0].(*ast.BlockStmt); ok {
			v.c.report(statements[0], "case statement doesn't require a block statement")
			return
		}
	}
	for _, stmt := range statements {
		if stmt, ok := stmt.(*ast.BlockStmt); ok && !v.hasDefinitions(stmt) {
			v.c.report(stmt, "block doesn't have definitions, can be simply deleted")
		}
	}
}

func (v *unnecessaryBlock) hasDefinitions(stmt *ast.BlockStmt) bool {
	for _, bs := range stmt.List {
		switch stmt := bs.(type) {
		case *ast.AssignStmt:
			if stmt.Tok == token.DEFINE {
				return true
			}
		case *ast.DeclStmt:
			if len(stmt.Decl.(*ast.GenDecl).Specs) != 0 {
				return true
			}
		}
	}
	return false
}

type typeUnparen struct {
	funcBodies
	c *context
}

func newTypeUnparen(c *context) walker {
	return typeExprWalker{v: &typeUnparen{c: c}, info: c.info}
}

func (v *typeUnparen) visitTypeExpr(e ast.Expr) bool {
	switch e := e.(type) {
	case *ast.ParenExpr:
		switch e.X.(type) {
		case *ast.StructType:
			v.c.report(e, "could simplify (struct{...}) to struct{...}")
		case *ast.InterfaceType:
			v.c.report(e, "could simplify (interface{...}) to interface{...}")
		default:
			return v.checkType(e)
		}
	case *ast.StructType, *ast.InterfaceType:
	default:
		return v.checkType(e)
	}
	return false
}

func (v *typeUnparen) checkType(e ast.Expr) bool {
	noParens := v.removeRedundantParens(astcopy.Expr(e))
	if !astequal.Expr(e, noParens) {
		v.c.report(e, "could simplify %s to %s", e, noParens)
	}
	return true
}

func (v *typeUnparen) removeRedundantParens(e ast.Expr) ast.Expr {
	switch e := e.(type) {
	case *ast.ParenExpr:
		return v.removeRedundantParens(e.X)
	case *ast.ArrayType:
		e.Elt = v.removeRedundantParens(e.Elt)
	case *ast.StarExpr:
		e.X = v.removeRedundantParens(e.X)
	case *ast.TypeAssertExpr:
		e.Type = v.removeRedundantParens(e.Type)
	case *ast.FuncType:
		for _, field := range e.Params.List {
			field.Type = v.removeRedundantParens(field.Type)
		}
		if e.Results != nil {
			for _, field := range e.Results.List {
				field.Type = v.removeRedundantParens(field.Type)
			}
		}
	case *ast.MapType:
		e.Key = v.removeRedundantParens(e.Key)
		e.Value = v.removeRedundantParens(e.Value)
	case *ast.ChanType:
		if valueWithParens, ok := e.Value.(*ast.ParenExpr); ok {
			if nestedChan, ok := valueWithParens.X.(*ast.ChanType); ok {
				const anyDir = ast.SEND | ast.RECV
				if nestedChan.Dir != anyDir || e.Dir != anyDir {
					valueWithParens.X = v.removeRedundantParens(valueWithParens.X)
					return e
				}
			}
		}
		e.Value = v.removeRedundantParens(e.Value)
	}
	return e
}

type builtinShadow struct {
	funcBodies
	c *context
}

func newBuiltinShadow(c *context) walker {
	return localDefWalker{v: &builtinShadow{c: c}, info: c.info}
}

func (v *builtinShadow) visitLocalDef(id *ast.Ident) {
	if isBuiltin(id.Name) {
		v.c.report(id, "shadowing of predeclared identifier: %s", id)
	}
}

type importShadow struct {
	funcBodies
	c       *context
	imports []importName
}

type importName struct {
	pkg  *types.Package
	name string
}

func newImportShadow(c *context) walker { return &importShadowWalker{v: &importShadow{c: c}} }

type importShadowWalker struct{ v *importShadow }

func (w *importShadowWalker) walkFile(f *ast.File) {
	w.v.imports = w.v.imports[:0]
	for _, spec := range f.Imports {
		var obj types.Object
		name := ""
		if spec.Name != nil {
			obj, name = w.v.c.info.ObjectOf(spec.Name), spec.Name.Name
		} else {
			obj = w.v.c.info.Implicits[spec]
			if obj != nil {
				name = obj.Name()
			}
		}
		if pkgName, ok := obj.(*types.PkgName); ok {
			w.v.imports = append(w.v.imports, importName{pkg: pkgName.Imported(), name: name})
		}
	}
	localDefWalker{v: w.v, info: w.v.c.info}.walkFile(f)
}

func (v *importShadow) visitLocalDef(id *ast.Ident) {
	for _, imp := range v.imports {
		if imp.name == id.Name && imp.name != "_" {
			if isStdlibPkg(imp.pkg) {
				v.c.report(id, "shadow of imported package '%s'", imp.name)
			} else {
				v.c.report(id, "shadow of imported from '%s' package '%s'", imp.pkg.Path(), imp.name)
			}
		}
	}
}
