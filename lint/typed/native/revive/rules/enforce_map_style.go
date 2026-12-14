package rules

import (
	"fmt"
	"go/ast"

	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/astutils"
	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/lint"
)

type enforceMapStyleType string

const (
	enforceMapStyleTypeAny     enforceMapStyleType = "any"
	enforceMapStyleTypeMake    enforceMapStyleType = "make"
	enforceMapStyleTypeLiteral enforceMapStyleType = "literal"
)

func mapStyleFromString(s string) (enforceMapStyleType, error) {
	switch s {
	case string(enforceMapStyleTypeAny), "":
		return enforceMapStyleTypeAny, nil
	case string(enforceMapStyleTypeMake):
		return enforceMapStyleTypeMake, nil
	case string(enforceMapStyleTypeLiteral):
		return enforceMapStyleTypeLiteral, nil
	default:
		return enforceMapStyleTypeAny, fmt.Errorf(
			"invalid map style: %s (expecting one of %v)",
			s,
			[]enforceMapStyleType{
				enforceMapStyleTypeAny,
				enforceMapStyleTypeMake,
				enforceMapStyleTypeLiteral,
			},
		)
	}
}

// EnforceMapStyleRule enforces a consistent way to initialize empty maps.
type EnforceMapStyleRule struct {
	enforceMapStyle enforceMapStyleType
}

var _ lint.ConfigurableRule = (*EnforceMapStyleRule)(nil)

// Configure selects make, a map literal or either form.
func (r *EnforceMapStyleRule) Configure(arguments lint.Arguments) error {
	if len(arguments) < 1 {
		r.enforceMapStyle = enforceMapStyleTypeAny
		return nil
	}

	enforceMapStyle, ok := arguments[0].(string)
	if !ok {
		return fmt.Errorf("invalid argument '%v' for 'enforce-map-style' rule. Expecting string, got %T", arguments[0], arguments[0])
	}

	var err error
	r.enforceMapStyle, err = mapStyleFromString(enforceMapStyle)
	if err != nil {
		return fmt.Errorf("invalid argument to the enforce-map-style rule: %w", err)
	}

	return nil
}

// Apply reports empty map initializers that violate the selected style.
func (r *EnforceMapStyleRule) Apply(file *lint.File, args lint.Arguments) []lint.Failure {
	return lint.RunVisitor(file, r, args)
}

// NewVisitor returns no visitor when all map initialization styles are allowed.
func (r *EnforceMapStyleRule) NewVisitor(file *lint.File, _ lint.Arguments) (ast.Visitor, func() []lint.Failure) {
	if r.enforceMapStyle == enforceMapStyleTypeAny {

		return nil, nil
	}
	var failures []lint.Failure
	return &inspectVisitor{visit: func(n ast.Node) {
		switch v := n.(type) {
		case *ast.CompositeLit:
			if r.enforceMapStyle != enforceMapStyleTypeMake {
				return
			}

			if !r.isMapType(v.Type) {
				return
			}

			isEmptyMap := len(v.Elts) > 0
			if isEmptyMap {
				return
			}

			failures = append(failures, lint.Failure{
				Confidence: 1,
				Node:       v,
				Category:   lint.FailureCategoryStyle,
				Failure:    "use make(map[type]type) instead of map[type]type{}",
			})
		case *ast.CallExpr:
			if r.enforceMapStyle != enforceMapStyleTypeLiteral {

				return
			}

			if !astutils.IsIdent(v.Fun, "make") {
				return
			}

			if len(v.Args) != 1 {

				return
			}

			if !r.isMapType(v.Args[0]) {

				return
			}

			failures = append(failures, lint.Failure{
				Confidence: 1,
				Node:       v.Args[0],
				Category:   lint.FailureCategoryStyle,
				Failure:    "use map[type]type{} instead of make(map[type]type)",
			})
		}
	}}, func() []lint.Failure { return failures }
}

// Name returns the revive rule name "enforce-map-style".
func (*EnforceMapStyleRule) Name() string {
	return "enforce-map-style"
}

func (r *EnforceMapStyleRule) isMapType(v ast.Expr) bool {
	switch t := v.(type) {
	case *ast.MapType:
		return true
	case *ast.Ident:
		if t.Obj == nil {
			return false
		}
		typeSpec, ok := t.Obj.Decl.(*ast.TypeSpec)
		if !ok {
			return false
		}
		return r.isMapType(typeSpec.Type)
	default:
		return false
	}
}
