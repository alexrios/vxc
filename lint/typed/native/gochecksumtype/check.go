package gochecksumtype

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"sort"
	"strings"

	"golang.org/x/tools/go/analysis"
)

type posError interface {
	error
	Pos() token.Pos
}

type inexhaustiveError struct {
	Position token.Pos
	Def      sumTypeDef
	Missing  []types.Object
}

func (e inexhaustiveError) Pos() token.Pos { return e.Position }

func (e inexhaustiveError) Error() string {
	return fmt.Sprintf(
		"exhaustiveness check failed for sum type %q (from %s): missing cases for %s",
		e.Def.Decl.TypeName, e.Def.Decl.Location, strings.Join(e.names(), ", "))
}

func (e inexhaustiveError) names() []string {
	list := make([]string, 0, len(e.Missing))
	for _, o := range e.Missing {
		list = append(list, o.Name())
	}
	sort.Strings(list)
	return list
}

func checkSwitch(pass *analysis.Pass, defs []sumTypeDef, swtch *ast.TypeSwitchStmt, c cfg) error {
	def, missing := missingVariantsInSwitch(pass, defs, swtch, c)
	if len(missing) > 0 {
		return inexhaustiveError{Position: swtch.Pos(), Def: *def, Missing: missing}
	}
	return nil
}

func missingVariantsInSwitch(pass *analysis.Pass, defs []sumTypeDef, swtch *ast.TypeSwitchStmt, c cfg) (*sumTypeDef, []types.Object) {
	asserted := findTypeAssertExpr(swtch)
	ty := pass.TypesInfo.TypeOf(asserted)
	if ty == nil {
		panic(fmt.Sprintf("no type found for asserted expression: %v", asserted))
	}
	def := findDef(defs, ty)
	if def == nil {
		return nil, nil
	}
	variantExprs, hasDefault := switchVariants(swtch)
	if c.defaultSignifiesExhaustive && hasDefault && !defaultClauseAlwaysPanics(swtch) {
		return def, nil
	}
	variantTypes := make([]types.Type, 0, len(variantExprs))
	for _, expr := range variantExprs {
		variantTypes = append(variantTypes, pass.TypesInfo.TypeOf(expr))
	}
	return def, def.missing(variantTypes, c.includeSharedInterfaces)
}

func switchVariants(swtch *ast.TypeSwitchStmt) (exprs []ast.Expr, hasDefault bool) {
	for _, stmt := range swtch.Body.List {
		clause := stmt.(*ast.CaseClause)
		if clause.List == nil {
			hasDefault = true
		} else {
			exprs = append(exprs, clause.List...)
		}
	}
	return
}

func defaultClauseAlwaysPanics(swtch *ast.TypeSwitchStmt) bool {
	var clause *ast.CaseClause
	for _, stmt := range swtch.Body.List {
		c := stmt.(*ast.CaseClause)
		if c.List == nil {
			clause = c
			break
		}
	}
	if clause == nil {
		panic("switch statement has no default clause")
	}
	if len(clause.Body) != 1 {
		return false
	}
	exprStmt, ok := clause.Body[0].(*ast.ExprStmt)
	if !ok {
		return false
	}
	callExpr, ok := exprStmt.X.(*ast.CallExpr)
	if !ok {
		return false
	}
	fun, ok := callExpr.Fun.(*ast.Ident)
	if !ok {
		return false
	}
	return fun.Name == "panic"
}

func findTypeAssertExpr(swtch *ast.TypeSwitchStmt) ast.Expr {
	var expr ast.Expr
	if assign, ok := swtch.Assign.(*ast.AssignStmt); ok {
		expr = assign.Rhs[0]
	} else {
		expr = swtch.Assign.(*ast.ExprStmt).X
	}
	return expr.(*ast.TypeAssertExpr).X
}

func findDef(defs []sumTypeDef, needle types.Type) *sumTypeDef {
	for i := range defs {
		def := &defs[i]
		if types.Identical(needle.Underlying(), def.Ty) {
			return def
		}
	}
	return nil
}
