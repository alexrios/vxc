package rules

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"strings"
	"sync"

	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/astutils"
	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/lint"
)

var zeroLiteral = sync.OnceValue(func() map[string]bool {
	return map[string]bool{
		"false": true,

		`'\x00'`: true,
		`'\000'`: true,

		`""`: true,
		"``": true,

		"0":   true,
		"0.":  true,
		"0.0": true,
		"0i":  true,
	}
})

// VarDeclarationsRule reduces redundancies around variable declaration.
type VarDeclarationsRule struct{}

// Apply applies the rule to given file.
func (r *VarDeclarationsRule) Apply(file *lint.File, args lint.Arguments) []lint.Failure {
	return lint.RunVisitor(file, r, args)
}

// NewVisitor checks variable declarations for redundant types and zero values.
func (r *VarDeclarationsRule) NewVisitor(file *lint.File, _ lint.Arguments) (ast.Visitor, func() []lint.Failure) {
	var failures []lint.Failure

	fileAst := file.AST
	walker := &lintVarDeclarations{
		file:    file,
		fileAst: fileAst,
		onFailure: func(failure lint.Failure) {
			failures = append(failures, failure)
		},
	}

	return walker, func() []lint.Failure { return failures }
}

// Name returns the rule name.
func (*VarDeclarationsRule) Name() string {
	return "var-declaration"
}

type lintVarDeclarations struct {
	fileAst   *ast.File
	file      *lint.File
	lastGen   *ast.GenDecl
	onFailure func(lint.Failure)
}

func (w *lintVarDeclarations) Visit(node ast.Node) ast.Visitor {
	switch v := node.(type) {
	case *ast.GenDecl:
		isVarOrConstDeclaration := v.Tok == token.CONST || v.Tok == token.VAR
		if !isVarOrConstDeclaration {
			return nil
		}
		w.lastGen = v
		return w
	case *ast.ValueSpec:
		isConstDeclaration := w.lastGen.Tok == token.CONST
		if isConstDeclaration {
			return nil
		}
		if len(v.Names) > 1 || v.Type == nil || len(v.Values) == 0 {
			return nil
		}
		rhs := v.Values[0]

		if astutils.IsIdent(v.Names[0], "_") {
			return nil
		}

		isZero := false
		if lit, ok := rhs.(*ast.BasicLit); ok {
			isZero = isZeroValue(lit.Value, v.Type)
		} else if astutils.IsIdent(rhs, "nil") {
			isZero = true
		}
		if isZero {
			w.onFailure(lint.Failure{
				Confidence: 0.9,
				Node:       rhs,
				Category:   lint.FailureCategoryZeroValue,
				Failure:    fmt.Sprintf("should drop = %s from declaration of var %s; it is the zero value", w.file.Render(rhs), v.Names[0]),
			})
			return nil
		}
		lhsTyp := w.file.Pkg.TypeOf(v.Type)
		rhsTyp := w.file.Pkg.TypeOf(rhs)

		if !validType(lhsTyp) || !validType(rhsTyp) {

			return nil
		}

		if !types.Identical(lhsTyp, rhsTyp) {

			return nil
		}

		if _, ok := v.Type.(*ast.InterfaceType); ok {
			return nil
		}

		if defType, ok := w.file.IsUntypedConst(rhs); ok && !astutils.IsIdent(v.Type, defType) {
			return nil
		}

		w.onFailure(lint.Failure{
			Category:   lint.FailureCategoryTypeInference,
			Confidence: 0.8,
			Node:       v.Type,
			Failure:    fmt.Sprintf("should omit type %s from declaration of var %s; it will be inferred from the right-hand side", w.file.Render(v.Type), v.Names[0]),
		})
		return nil
	}
	return w
}

func validType(t types.Type) bool {
	return t != nil &&
		t != types.Typ[types.Invalid] &&
		!strings.Contains(t.String(), "invalid type")
}

func isZeroValue(litValue string, typ ast.Expr) bool {
	switch val := typ.(type) {
	case *ast.Ident:
		if val.Name == "any" {
			return litValue == "nil"
		}
	case *ast.InterfaceType:
		return litValue == "nil"
	}

	return zeroLiteral()[litValue]
}
