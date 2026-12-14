package rules

import (
	"fmt"
	"go/ast"

	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/astutils"
	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/lint"
)

type enforceSliceStyleType string

const (
	enforceSliceStyleTypeAny     enforceSliceStyleType = "any"
	enforceSliceStyleTypeMake    enforceSliceStyleType = "make"
	enforceSliceStyleTypeLiteral enforceSliceStyleType = "literal"
	enforceSliceStyleTypeNil     enforceSliceStyleType = "nil"
)

func sliceStyleFromString(s string) (enforceSliceStyleType, error) {
	switch s {
	case string(enforceSliceStyleTypeAny), "":
		return enforceSliceStyleTypeAny, nil
	case string(enforceSliceStyleTypeMake):
		return enforceSliceStyleTypeMake, nil
	case string(enforceSliceStyleTypeLiteral):
		return enforceSliceStyleTypeLiteral, nil
	case string(enforceSliceStyleTypeNil):
		return enforceSliceStyleTypeNil, nil
	default:
		return enforceSliceStyleTypeAny, fmt.Errorf(
			"invalid slice style: %s (expecting one of %v)",
			s,
			[]enforceSliceStyleType{
				enforceSliceStyleTypeAny,
				enforceSliceStyleTypeMake,
				enforceSliceStyleTypeLiteral,
				enforceSliceStyleTypeNil,
			},
		)
	}
}

// EnforceSliceStyleRule enforces a consistent way to initialize empty slices.
type EnforceSliceStyleRule struct {
	enforceSliceStyle enforceSliceStyleType
}

var _ lint.ConfigurableRule = (*EnforceSliceStyleRule)(nil)

// Configure selects nil, make, a slice literal or any of these forms.
func (r *EnforceSliceStyleRule) Configure(arguments lint.Arguments) error {
	if len(arguments) < 1 {
		r.enforceSliceStyle = enforceSliceStyleTypeAny
		return nil
	}

	enforceSliceStyle, ok := arguments[0].(string)
	if !ok {
		return fmt.Errorf("invalid argument '%v' for 'enforce-slice-style' rule. Expecting string, got %T", arguments[0], arguments[0])
	}

	var err error
	r.enforceSliceStyle, err = sliceStyleFromString(enforceSliceStyle)
	if err != nil {
		return fmt.Errorf("invalid argument to the enforce-slice-style rule: %w", err)
	}
	return nil
}

// Apply reports empty slice initializers that violate the selected style.
func (r *EnforceSliceStyleRule) Apply(file *lint.File, args lint.Arguments) []lint.Failure {
	return lint.RunVisitor(file, r, args)
}

// NewVisitor returns no visitor when all slice initialization styles are allowed.
func (r *EnforceSliceStyleRule) NewVisitor(file *lint.File, _ lint.Arguments) (ast.Visitor, func() []lint.Failure) {
	if r.enforceSliceStyle == enforceSliceStyleTypeAny {

		return nil, nil
	}

	var failures []lint.Failure

	var stack []ast.Node
	return &inspectVisitor{visit: func(n ast.Node) {
		if n == nil {
			stack = stack[:len(stack)-1]
			return
		}

		var parent ast.Node
		if len(stack) > 0 {
			parent = stack[len(stack)-1]
		}
		stack = append(stack, n)

		switch v := n.(type) {
		case *ast.CompositeLit:
			switch r.enforceSliceStyle {
			case enforceSliceStyleTypeMake, enforceSliceStyleTypeNil:

			default:
				return
			}

			if !r.isSliceType(v.Type) {
				return
			}

			isNotEmptySlice := len(v.Elts) > 0
			if isNotEmptySlice {
				return
			}

			var failureMessage string
			if r.enforceSliceStyle == enforceSliceStyleTypeNil {
				failureMessage = nilSliceFailureMessage(parent, "[]type{}")
			} else {
				failureMessage = "use make([]type) instead of []type{} (or declare nil slice)"
			}
			failures = append(failures, lint.Failure{
				Confidence: 1,
				Node:       v,
				Category:   lint.FailureCategoryStyle,
				Failure:    failureMessage,
			})
		case *ast.CallExpr:
			switch r.enforceSliceStyle {
			case enforceSliceStyleTypeLiteral, enforceSliceStyleTypeNil:
			default:

				return
			}

			if !astutils.IsIdent(v.Fun, "make") {
				return
			}

			isInvalidMakeDeclaration := len(v.Args) < 2
			if isInvalidMakeDeclaration {
				return
			}

			if !r.isSliceType(v.Args[0]) {

				return
			}

			arg, ok := v.Args[1].(*ast.BasicLit)
			if !ok {

				return
			}

			isSliceSizeNotZero := arg.Value != "0"
			if isSliceSizeNotZero {
				return
			}

			if len(v.Args) > 2 {
				arg, ok := v.Args[2].(*ast.BasicLit)
				if !ok {

					return
				}

				isNonZeroCapacitySlice := arg.Value != "0"
				if isNonZeroCapacitySlice {
					return
				}
			}

			var failureMessage string
			if r.enforceSliceStyle == enforceSliceStyleTypeNil {
				failureMessage = nilSliceFailureMessage(parent, "make([]type, 0)")
			} else {
				failureMessage = "use []type{} instead of make([]type, 0) (or declare nil slice)"
			}
			failures = append(failures, lint.Failure{
				Confidence: 1,
				Node:       v.Args[0],
				Category:   lint.FailureCategoryStyle,
				Failure:    failureMessage,
			})
		}
	}}, func() []lint.Failure { return failures }
}

// Name returns the revive rule name "enforce-slice-style".
func (*EnforceSliceStyleRule) Name() string {
	return "enforce-slice-style"
}

func nilSliceFailureMessage(parent ast.Node, instead string) string {
	if _, ok := parent.(*ast.ValueSpec); ok {
		return "use nil slice declaration (e.g. var args []type) instead of " + instead
	}
	return "use nil slice (e.g. []type(nil)) instead of " + instead
}

func (r *EnforceSliceStyleRule) isSliceType(v ast.Expr) bool {
	switch t := v.(type) {
	case *ast.ArrayType:
		if t.Len != nil {

			return false
		}

		return true
	case *ast.Ident:
		if t.Obj == nil {
			return false
		}
		typeSpec, ok := t.Obj.Decl.(*ast.TypeSpec)
		if !ok {
			return false
		}
		return r.isSliceType(typeSpec.Type)
	default:
		return false
	}
}
