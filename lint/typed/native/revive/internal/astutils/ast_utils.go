// Package astutils holds the AST helpers shared by the ported revive rules.
package astutils

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/printer"
	"go/token"
	"go/types"
	"regexp"
	"slices"
)

// FuncSignatureIs returns true if the given func decl satisfies a signature characterized
// by the given name, parameters types and return types; false otherwise.
func FuncSignatureIs(funcDecl *ast.FuncDecl, wantName string, wantParametersTypes, wantResultsTypes []string) bool {
	if wantName != funcDecl.Name.String() {
		return false
	}

	funcResultsTypes := GetTypeNames(funcDecl.Type.Results)
	if !slices.Equal(wantResultsTypes, funcResultsTypes) {
		return false
	}

	return funcParametersSignatureIs(funcDecl, wantParametersTypes)
}

func funcParametersSignatureIs(funcDecl *ast.FuncDecl, wantParametersTypes []string) bool {
	funcParametersTypes := GetTypeNames(funcDecl.Type.Params)

	return slices.Equal(wantParametersTypes, funcParametersTypes)
}

// GetTypeNames yields an slice with the string representation of the types of given fields.
// It yields nil if the field list is nil.
func GetTypeNames(fields *ast.FieldList) []string {
	if fields == nil {
		return nil
	}

	result := []string{}

	for _, field := range fields.List {
		typeName := getFieldTypeName(field.Type)
		if field.Names == nil {
			result = append(result, typeName)
			continue
		}

		for range field.Names {
			result = append(result, typeName)
		}
	}

	return result
}

func getFieldTypeName(typ ast.Expr) string {
	switch f := typ.(type) {
	case *ast.Ident:
		return f.Name
	case *ast.SelectorExpr:
		return getFieldTypeName(f.X) + "." + getFieldTypeName(f.Sel)
	case *ast.StarExpr:
		return "*" + getFieldTypeName(f.X)
	case *ast.IndexExpr:
		return getFieldTypeName(f.X) + "[" + getFieldTypeName(f.Index) + "]"
	case *ast.ArrayType:
		return "[]" + getFieldTypeName(f.Elt)
	case *ast.InterfaceType:
		return "interface{}"
	default:
		return "UNHANDLED_TYPE"
	}
}

// IsStringLiteral returns true if the given expression is a string literal, false otherwise.
func IsStringLiteral(e ast.Expr) bool {
	sl, ok := e.(*ast.BasicLit)

	return ok && sl.Kind == token.STRING
}

// IsCgoExported returns true if the given function declaration is exported as Cgo function, false otherwise.
func IsCgoExported(f *ast.FuncDecl) bool {
	if f.Recv != nil || f.Doc == nil {
		return false
	}

	cgoExport := regexp.MustCompile(fmt.Sprintf("(?m)^//export %s$", regexp.QuoteMeta(f.Name.Name)))
	for _, c := range f.Doc.List {
		if cgoExport.MatchString(c.Text) {
			return true
		}
	}
	return false
}

// IsIdent returns true if the given expression is the identifier with name ident, false otherwise.
func IsIdent(expr ast.Expr, ident string) bool {
	id, ok := expr.(*ast.Ident)
	return ok && id.Name == ident
}

// IsPkgDotName returns true if the given expression is a selector expression of the form <pkg>.<name>, false otherwise.
func IsPkgDotName(expr ast.Expr, pkg, name string) bool {
	sel, ok := expr.(*ast.SelectorExpr)
	return ok && IsIdent(sel.X, pkg) && IsIdent(sel.Sel, name)
}

// IsPointerToPkgDotType returns true if typ is a pointer to the named type pkgPath.typeName.
func IsPointerToPkgDotType(typ types.Type, pkgPath, typeName string) bool {
	ptrType, ok := typ.(*types.Pointer)
	if !ok {
		return false
	}

	namedType, ok := ptrType.Elem().(*types.Named)
	if !ok {
		return false
	}

	obj := namedType.Obj()
	return obj != nil && obj.Pkg() != nil && obj.Pkg().Path() == pkgPath && obj.Name() == typeName
}

// PickNodes yields a list of nodes by picking them from a sub-ast with root node n.
// Nodes are selected by applying the selector function.
func PickNodes(n ast.Node, selector func(n ast.Node) bool) []ast.Node {
	var result []ast.Node

	if n == nil {
		return result
	}

	onSelect := func(n ast.Node) {
		result = append(result, n)
	}
	p := &picker{selector: selector, onSelect: onSelect}
	ast.Walk(p, n)
	return result
}

type picker struct {
	selector func(n ast.Node) bool
	onSelect func(n ast.Node)
}

func (p *picker) Visit(node ast.Node) ast.Visitor {
	if p.selector == nil {
		return nil
	}

	if p.selector(node) {
		p.onSelect(node)
	}

	return p
}

// SeekNode yields the first node selected by the given selector function in the AST subtree with root n.
// The function returns nil if no matching node is found in the subtree.
func SeekNode[T ast.Node](n ast.Node, selector func(n ast.Node) bool) T {
	var result T

	if n == nil {
		return result
	}

	if selector == nil {
		return result
	}

	onSelect := func(n ast.Node) {
		result, _ = n.(T)
	}

	p := &seeker{selector: selector, onSelect: onSelect, found: false}
	ast.Walk(p, n)

	return result
}

type seeker struct {
	selector func(n ast.Node) bool
	onSelect func(n ast.Node)
	found    bool
}

func (s *seeker) Visit(node ast.Node) ast.Visitor {
	if s.found {
		return nil
	}

	if s.selector(node) {
		s.onSelect(node)
		s.found = true
		return nil
	}

	return s
}

var gofmtConfig = &printer.Config{Tabwidth: 8}

// GoFmt returns a string representation of an AST subtree.
func GoFmt(x any) string {
	buf := bytes.Buffer{}
	fs := token.NewFileSet()
	_ = gofmtConfig.Fprint(&buf, fs, x)
	return buf.String()
}
