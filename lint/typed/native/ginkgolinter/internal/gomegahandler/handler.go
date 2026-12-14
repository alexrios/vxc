// Package gomegahandler is part of the ginkgolinter translation.
package gomegahandler

import (
	"go/ast"
	gotypes "go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
)

const (
	importPath = `"github.com/onsi/gomega"`
)

// GomegaBasicInfo is the gomega basic info.
type GomegaBasicInfo struct {
	MethodName string

	HasErrorMethod bool

	RootCall *ast.CallExpr

	RootCallType CallType
}

// CallType is the call type.
type CallType int

const (
	// OtherCall is the other call.
	OtherCall CallType = iota

	// SyncAssertionCall is the sync assertion call.
	SyncAssertionCall

	// AsyncAssertionCall is the async assertion call.
	AsyncAssertionCall

	// MatcherCall is the matcher call.
	MatcherCall
)

// GetGomegaHandler returns the gomega handler.
func GetGomegaHandler(file *ast.File, pass *analysis.Pass) *Handler {

	gtypesPkg := getPackage(pass.Pkg, "github.com/onsi/gomega/types")
	if gtypesPkg == nil {
		return nil
	}

	assertionInterface := lookupInterface(gtypesPkg, "Assertion")
	asyncAssertionInterface := lookupInterface(gtypesPkg, "AsyncAssertion")
	matcherInterface := lookupInterface(gtypesPkg, "GomegaMatcher")

	name := "gomega"
	for _, imp := range file.Imports {
		if imp.Path.Value != importPath {
			continue
		}

		switch n := imp.Name.String(); n {
		case ".":
			name = ""
		case "<nil>":
		default:
			name = n
		}
	}

	return &Handler{
		name:                    name,
		pass:                    pass,
		syncAssertionInterface:  assertionInterface,
		asyncAssertionInterface: asyncAssertionInterface,
		matcherInterface:        matcherInterface,
	}
}

func getPackage(pkg *gotypes.Package, importName string) *gotypes.Package {
	return getPackageRecursively(pkg, importName, make(map[*gotypes.Package]bool))
}

func getPackageRecursively(pkg *gotypes.Package, importName string, seen map[*gotypes.Package]bool) *gotypes.Package {
	if seen[pkg] {

		return nil
	}
	seen[pkg] = true

	if strings.HasSuffix(pkg.Path(), importName) {
		return pkg
	}
	for _, pkg := range pkg.Imports() {
		if pkg := getPackageRecursively(pkg, importName, seen); pkg != nil {
			return pkg
		}
	}
	return nil
}

func lookupInterface(pkg *gotypes.Package, name string) *gotypes.Interface {
	def := pkg.Scope().Lookup(name)
	if def == nil {
		return nil
	}
	if i, ok := def.Type().Underlying().(*gotypes.Interface); ok {
		return i
	}
	return nil
}

// Handler recognises one kind of gomega or ginkgo call.
type Handler struct {
	name string
	pass *analysis.Pass

	syncAssertionInterface, asyncAssertionInterface, matcherInterface *gotypes.Interface
}

// GetGomegaBasicInfo returns the gomega basic info.
func (g *Handler) GetGomegaBasicInfo(expr *ast.CallExpr) (info *GomegaBasicInfo) {
	hasErrorMethod := false
	for {

		if actualFunc, ok := expr.Fun.(*ast.SelectorExpr); ok && (g.implements(actualFunc.X, g.syncAssertionInterface) || g.implements(actualFunc.X, g.asyncAssertionInterface) || g.implements(actualFunc.X, g.matcherInterface)) {
			x, ok := actualFunc.X.(*ast.CallExpr)
			if !ok {

				return nil
			}
			if actualFunc.Sel.Name == "Error" {
				hasErrorMethod = true
			}

			expr = x
			continue
		}

		if callType := g.callType(expr); callType != OtherCall {

			info := &GomegaBasicInfo{
				HasErrorMethod: hasErrorMethod,
				RootCall:       expr,
				RootCallType:   callType,
			}
			switch actualFunc := expr.Fun.(type) {
			case *ast.Ident:
				info.MethodName = actualFunc.Name
			case *ast.SelectorExpr:
				info.MethodName = actualFunc.Sel.Name
			}
			return info
		}

		return nil
	}
}

// ReplaceFunction replaces the function.
func (g *Handler) ReplaceFunction(caller *ast.CallExpr, newExpr *ast.Ident) {
	switch f := caller.Fun.(type) {
	case *ast.Ident:
		caller.Fun = newExpr
	case *ast.SelectorExpr:
		f.Sel = newExpr
	}
}

// GetNewWrapperMatcher returns the new wrapper matcher.
func (g *Handler) GetNewWrapperMatcher(name string, existing *ast.CallExpr) *ast.CallExpr {
	if g.name == "" {
		return &ast.CallExpr{
			Fun:  ast.NewIdent(name),
			Args: []ast.Expr{existing},
		}
	}

	return &ast.CallExpr{
		Fun: &ast.SelectorExpr{
			X:   ast.NewIdent(g.name),
			Sel: ast.NewIdent(name),
		},
		Args: []ast.Expr{existing},
	}
}

func (g *Handler) implements(expr ast.Expr, i *gotypes.Interface) bool {
	if i == nil {

		return false
	}
	exprType, ok := g.pass.TypesInfo.Types[expr]
	return ok && gotypes.Implements(exprType.Type, i)
}

func (g *Handler) callType(expr ast.Expr) CallType {
	switch {
	case g.implements(expr, g.syncAssertionInterface):
		return SyncAssertionCall
	case g.implements(expr, g.asyncAssertionInterface):
		return AsyncAssertionCall
	case g.implements(expr, g.matcherInterface):
		return MatcherCall
	default:
		return OtherCall
	}
}

// GetActualExprClone returns the actual expr clone.
func (g *Handler) GetActualExprClone(origRootCall *ast.CallExpr, origFunc, cloneFunc *ast.SelectorExpr) (cloneRootCall *ast.CallExpr) {
	cloneExpr, ok := cloneFunc.X.(*ast.CallExpr)
	if !ok {
		return nil
	}
	origExpr, ok := origFunc.X.(*ast.CallExpr)
	if !ok {
		return nil
	}

	if origExpr == origRootCall {

		return cloneExpr
	}

	cloneInnerFunc, ok := cloneExpr.Fun.(*ast.SelectorExpr)
	if !ok {
		return nil
	}
	origInnerFunc, ok := origExpr.Fun.(*ast.SelectorExpr)
	if !ok {
		return nil
	}
	return g.GetActualExprClone(origRootCall, origInnerFunc, cloneInnerFunc)
}
