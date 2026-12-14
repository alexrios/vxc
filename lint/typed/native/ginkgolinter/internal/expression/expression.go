// Package expression is part of the ginkgolinter translation.
package expression

import (
	"fmt"
	"go/ast"
	"go/token"
	gotypes "go/types"

	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/formatter"

	"github.com/go-toolsmith/astcopy"
	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/expression/actual"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/expression/matcher"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/expression/value"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/gomegahandler"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/gomegainfo"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/reverseassertion"
)

// GomegaExpression is the gomega expression.
type GomegaExpression struct {
	orig  *ast.CallExpr
	clone *ast.CallExpr

	assertionFuncName     string
	origAssertionFuncName string
	actualFuncName        string

	isAsync bool

	actual  *actual.Actual
	matcher *matcher.Matcher

	handler *gomegahandler.Handler
}

// New returns a new .
func New(origExpr *ast.CallExpr, pass *analysis.Pass, handler *gomegahandler.Handler, timePkg string) (gexp *GomegaExpression) {
	info := handler.GetGomegaBasicInfo(origExpr)
	if info == nil {
		return nil
	}

	switch info.RootCallType {
	case gomegahandler.AsyncAssertionCall, gomegahandler.SyncAssertionCall:

	default:

		return nil
	}

	origSel, ok := origExpr.Fun.(*ast.SelectorExpr)
	if !ok || !gomegainfo.IsAssertionFunc(origSel.Sel.Name) {
		return &GomegaExpression{
			orig:           origExpr,
			actualFuncName: info.MethodName,
		}
	}

	exprClone := astcopy.CallExpr(origExpr)
	selClone := exprClone.Fun.(*ast.SelectorExpr)

	origActual := info.RootCall
	if origActual == nil {
		return nil
	}

	actualClone := handler.GetActualExprClone(origActual, origSel, selClone)
	if actualClone == nil {
		return nil
	}

	actl, ok := actual.New(origExpr, exprClone, actualClone, pass, timePkg, info)
	if !ok {
		return nil
	}

	origMatcher, ok := origExpr.Args[0].(*ast.CallExpr)
	if !ok {
		return nil
	}

	matcherClone := exprClone.Args[0].(*ast.CallExpr)

	mtchr := matcher.New(origMatcher, matcherClone, pass, handler)
	if mtchr == nil {
		return nil
	}

	exprClone.Args[0] = mtchr.Clone

	gexp = &GomegaExpression{
		orig:  origExpr,
		clone: exprClone,

		assertionFuncName:     origSel.Sel.Name,
		origAssertionFuncName: origSel.Sel.Name,
		actualFuncName:        info.MethodName,

		isAsync: actl.IsAsync(),

		actual:  actl,
		matcher: mtchr,

		handler: handler,
	}

	if mtchr.ShouldReverseLogic() {
		gexp.ReverseAssertionFuncLogic()
	}

	return gexp
}

// IsMissingAssertion reports whether missing assertion.
func (e *GomegaExpression) IsMissingAssertion() bool {
	return e.matcher == nil
}

// GetActualFuncName returns the actual func name.
func (e *GomegaExpression) GetActualFuncName() string {
	if e == nil {
		return ""
	}
	return e.actualFuncName
}

// GetAssertFuncName returns the assert func name.
func (e *GomegaExpression) GetAssertFuncName() string {
	if e == nil {
		return ""
	}
	return e.assertionFuncName
}

// GetOrigAssertFuncName returns the orig assert func name.
func (e *GomegaExpression) GetOrigAssertFuncName() string {
	if e == nil {
		return ""
	}
	return e.origAssertionFuncName
}

// IsAsync reports whether async.
func (e *GomegaExpression) IsAsync() bool {
	return e.isAsync
}

// ReverseAssertionFuncLogic returns the reverse assertion func logic.
func (e *GomegaExpression) ReverseAssertionFuncLogic() {
	assertionFunc := e.clone.Fun.(*ast.SelectorExpr).Sel
	newName := reverseassertion.ChangeAssertionLogic(assertionFunc.Name)
	assertionFunc.Name = newName
	e.assertionFuncName = newName
}

// ReplaceAssertionMethod replaces the assertion method.
func (e *GomegaExpression) ReplaceAssertionMethod(name string) {
	e.clone.Fun.(*ast.SelectorExpr).Sel.Name = name
}

// ReplaceMatcherFuncName replaces the matcher func name.
func (e *GomegaExpression) ReplaceMatcherFuncName(name string) {
	e.matcher.ReplaceMatcherFuncName(name)
}

// ReplaceMatcherArgs replaces the matcher args.
func (e *GomegaExpression) ReplaceMatcherArgs(newArgs []ast.Expr) {
	e.matcher.ReplaceMatcherArgs(newArgs)
}

// RemoveMatcherArgs returns the remove matcher args.
func (e *GomegaExpression) RemoveMatcherArgs() {
	e.matcher.ReplaceMatcherArgs(nil)
}

// ReplaceActual replaces the actual.
func (e *GomegaExpression) ReplaceActual(newArg ast.Expr) {
	e.actual.ReplaceActual(newArg)
}

// ReplaceActualWithItsFirstArg replaces the actual with its first arg.
func (e *GomegaExpression) ReplaceActualWithItsFirstArg() {
	e.actual.ReplaceActualWithItsFirstArg()
}

func (e *GomegaExpression) replaceMathcerFuncNoArgs(name string) {
	e.matcher.ReplaceMatcherFuncName(name)
	e.RemoveMatcherArgs()
}

// SetMatcherBeZero sets the matcher be zero.
func (e *GomegaExpression) SetMatcherBeZero() {
	e.replaceMathcerFuncNoArgs("BeZero")
}

// SetMatcherBeEmpty sets the matcher be empty.
func (e *GomegaExpression) SetMatcherBeEmpty() {
	e.replaceMathcerFuncNoArgs("BeEmpty")
}

// SetLenNumericMatcher sets the len numeric matcher.
func (e *GomegaExpression) SetLenNumericMatcher() {
	if m, ok := e.matcher.GetMatcherInfo().(value.Valuer); ok && m.IsValueZero() {
		e.SetMatcherBeEmpty()
	} else {
		e.ReplaceMatcherFuncName("HaveLen")
		e.ReplaceMatcherArgs([]ast.Expr{m.GetValueExpr()})
	}
}

// SetLenNumericActual sets the len numeric actual.
func (e *GomegaExpression) SetLenNumericActual() {
	if m, ok := e.matcher.GetMatcherInfo().(value.Valuer); ok && m.IsValueZero() {
		e.SetMatcherBeEmpty()
	} else {
		e.ReplaceMatcherFuncName("HaveLen")
		e.ReplaceMatcherArgs([]ast.Expr{m.GetValueExpr()})
	}
}

// SetMatcherLen sets the matcher len.
func (e *GomegaExpression) SetMatcherLen(arg ast.Expr) {
	e.ReplaceMatcherFuncName("HaveLen")
	e.ReplaceMatcherArgs([]ast.Expr{arg})
}

// SetMatcherCap sets the matcher cap.
func (e *GomegaExpression) SetMatcherCap(arg ast.Expr) {
	e.ReplaceMatcherFuncName("HaveCap")
	e.ReplaceMatcherArgs([]ast.Expr{arg})
}

// SetMatcherCapZero sets the matcher cap zero.
func (e *GomegaExpression) SetMatcherCapZero() {
	e.ReplaceMatcherFuncName("HaveCap")
	e.ReplaceMatcherArgs([]ast.Expr{&ast.BasicLit{Kind: token.INT, Value: "0"}})
}

// SetMatcherSucceed sets the matcher succeed.
func (e *GomegaExpression) SetMatcherSucceed() {
	e.replaceMathcerFuncNoArgs("Succeed")
}

// SetMatcherHaveOccurred sets the matcher have occurred.
func (e *GomegaExpression) SetMatcherHaveOccurred() {
	e.replaceMathcerFuncNoArgs("HaveOccurred")
}

// SetMatcherBeNil sets the matcher be nil.
func (e *GomegaExpression) SetMatcherBeNil() {
	e.replaceMathcerFuncNoArgs("BeNil")
}

// SetMatcherBeTrue sets the matcher be true.
func (e *GomegaExpression) SetMatcherBeTrue() {
	e.replaceMathcerFuncNoArgs("BeTrue")
}

// SetMatcherBeFalse sets the matcher be false.
func (e *GomegaExpression) SetMatcherBeFalse() {
	e.replaceMathcerFuncNoArgs("BeFalse")
}

// SetMatcherHaveValue sets the matcher have value.
func (e *GomegaExpression) SetMatcherHaveValue() {
	newMatcherExp := e.handler.GetNewWrapperMatcher("HaveValue", e.matcher.Clone)
	e.clone.Args[0] = newMatcherExp
	e.matcher.Clone = newMatcherExp
}

// SetMatcherEqual sets the matcher equal.
func (e *GomegaExpression) SetMatcherEqual(arg ast.Expr) {
	e.ReplaceMatcherFuncName("Equal")
	e.ReplaceMatcherArgs([]ast.Expr{arg})
}

// SetMatcherBeIdenticalTo sets the matcher be identical to.
func (e *GomegaExpression) SetMatcherBeIdenticalTo(arg ast.Expr) {
	e.ReplaceMatcherFuncName("BeIdenticalTo")
	e.ReplaceMatcherArgs([]ast.Expr{arg})
}

// SetMatcherBeNumerically sets the matcher be numerically.
func (e *GomegaExpression) SetMatcherBeNumerically(op token.Token, arg ast.Expr) {
	e.ReplaceMatcherFuncName("BeNumerically")
	e.ReplaceMatcherArgs([]ast.Expr{
		&ast.BasicLit{Kind: token.STRING, Value: fmt.Sprintf("%q", op.String())},
		arg,
	})
}

// IsNegativeAssertion reports whether negative assertion.
func (e *GomegaExpression) IsNegativeAssertion() bool {
	return reverseassertion.IsNegativeLogic(e.assertionFuncName)
}

// GetClone returns the clone.
func (e *GomegaExpression) GetClone() *ast.CallExpr {
	return e.clone
}

// GetActualClone returns the actual clone.
func (e *GomegaExpression) GetActualClone() *ast.CallExpr {
	return e.actual.Clone
}

// AppendWithArgsToActual appends the with args to actual.
func (e *GomegaExpression) AppendWithArgsToActual() {
	e.actual.AppendWithArgsMethod()
}

// GetAsyncActualArg returns the async actual arg.
func (e *GomegaExpression) GetAsyncActualArg() *actual.AsyncArg {
	return e.actual.GetAsyncArg()
}

// GetActualArg returns the actual arg.
func (e *GomegaExpression) GetActualArg() actual.ArgPayload {
	return e.actual.Arg
}

// GetActualArgExpr returns the actual arg expr.
func (e *GomegaExpression) GetActualArgExpr() ast.Expr {
	return e.actual.GetActualArg()
}

// GetActualArgGOType returns the actual arg go type.
func (e *GomegaExpression) GetActualArgGOType() gotypes.Type {
	return e.actual.ArgGOType()
}

// ActualArgTypeIs returns the actual arg type is.
func (e *GomegaExpression) ActualArgTypeIs(other actual.ArgType) bool {
	return e.actual.Arg.ArgType().Is(other)
}

// IsActualTuple reports whether actual tuple.
func (e *GomegaExpression) IsActualTuple() bool {
	return e.actual.IsTuple()
}

// GetMatcher returns the matcher.
func (e *GomegaExpression) GetMatcher() *matcher.Matcher {
	return e.matcher
}

// GetMatcherInfo returns the matcher info.
func (e *GomegaExpression) GetMatcherInfo() matcher.Info {
	return e.matcher.GetMatcherInfo()
}

// MatcherTypeIs returns the matcher type is.
func (e *GomegaExpression) MatcherTypeIs(other matcher.Type) bool {
	return e.matcher.GetMatcherInfo().Type().Is(other)
}

// FormatOrig returns the format orig.
func (e *GomegaExpression) FormatOrig(frm *formatter.GoFmtFormatter) string {
	return frm.Format(e.orig)
}

// HasDescription returns the has description.
func (e *GomegaExpression) HasDescription() bool {
	if e == nil || e.orig == nil {
		return false
	}
	return len(e.orig.Args) > 1
}
