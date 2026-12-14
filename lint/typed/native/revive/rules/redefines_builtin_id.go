package rules

import (
	"fmt"
	"go/ast"
	"go/token"
	"maps"
	"sync"

	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/lint"
)

var builtInConstAndVars = sync.OnceValue(func() map[string]bool {
	return map[string]bool{
		"true":  true,
		"false": true,
		"iota":  true,
		"nil":   true,
	}
})

var builtFunctions = sync.OnceValue(func() map[string]bool {
	return map[string]bool{
		"append":  true,
		"cap":     true,
		"close":   true,
		"complex": true,
		"copy":    true,
		"delete":  true,
		"imag":    true,
		"len":     true,
		"make":    true,
		"new":     true,
		"panic":   true,
		"print":   true,
		"println": true,
		"real":    true,
		"recover": true,
	}
})

var builtFunctionsAfterGo121 = sync.OnceValue(func() map[string]bool {
	return map[string]bool{
		"clear": true,
		"max":   true,
		"min":   true,
	}
})

var builtInTypes = sync.OnceValue(func() map[string]bool {
	return map[string]bool{
		"bool":       true,
		"byte":       true,
		"comparable": true,
		"complex128": true,
		"complex64":  true,
		"error":      true,
		"float32":    true,
		"float64":    true,
		"int":        true,
		"int16":      true,
		"int32":      true,
		"int64":      true,
		"int8":       true,
		"rune":       true,
		"string":     true,
		"uint":       true,
		"uint16":     true,
		"uint32":     true,
		"uint64":     true,
		"uint8":      true,
		"uintptr":    true,
		"any":        true,
	}
})

// RedefinesBuiltinIDRule warns when a builtin identifier is shadowed.
type RedefinesBuiltinIDRule struct{}

// Apply applies the rule to given file.
func (r *RedefinesBuiltinIDRule) Apply(file *lint.File, args lint.Arguments) []lint.Failure {
	return lint.RunVisitor(file, r, args)
}

// NewVisitor checks for shadowing of built-ins available in the target Go version.
func (r *RedefinesBuiltinIDRule) NewVisitor(file *lint.File, _ lint.Arguments) (ast.Visitor, func() []lint.Failure) {
	var failures []lint.Failure

	onFailure := func(failure lint.Failure) {
		failures = append(failures, failure)
	}

	builtFuncs := maps.Clone(builtFunctions())
	if file.Pkg.IsAtLeastGoVersion(lint.Go121) {
		maps.Copy(builtFuncs, builtFunctionsAfterGo121())
	}
	w := &lintRedefinesBuiltinID{
		onFailure:           onFailure,
		builtInConstAndVars: builtInConstAndVars(),
		builtFunctions:      builtFuncs,
		builtInTypes:        builtInTypes(),
	}
	return w, func() []lint.Failure { return failures }
}

// Name returns the rule name.
func (*RedefinesBuiltinIDRule) Name() string {
	return "redefines-builtin-id"
}

type lintRedefinesBuiltinID struct {
	onFailure           func(lint.Failure)
	builtInConstAndVars map[string]bool
	builtFunctions      map[string]bool
	builtInTypes        map[string]bool
}

func (w *lintRedefinesBuiltinID) Visit(node ast.Node) ast.Visitor {
	switch n := node.(type) {
	case *ast.GenDecl:
		switch n.Tok {
		case token.TYPE:
			if len(n.Specs) < 1 {
				return nil
			}
			typeSpec, ok := n.Specs[0].(*ast.TypeSpec)
			if !ok {
				return nil
			}
			id := typeSpec.Name.Name
			if ok, bt := w.isBuiltIn(id); ok {
				w.addFailure(n, fmt.Sprintf("redefinition of the built-in %s %s", bt, id))
			}
		case token.VAR, token.CONST:
			for _, vs := range n.Specs {
				valSpec, ok := vs.(*ast.ValueSpec)
				if !ok {
					continue
				}
				for _, name := range valSpec.Names {
					if ok, bt := w.isBuiltIn(name.Name); ok {
						w.addFailure(n, fmt.Sprintf("redefinition of the built-in %s %s", bt, name))
					}
				}
			}
		default:
			return nil
		}

	case *ast.FuncDecl:
		if n.Recv != nil {
			return w
		}

		id := n.Name.Name
		if ok, bt := w.isBuiltIn(id); ok {
			w.addFailure(n, fmt.Sprintf("redefinition of the built-in %s %s", bt, id))
		}
	case *ast.FuncType:
		var fields []*ast.Field
		if n.TypeParams != nil {
			fields = append(fields, n.TypeParams.List...)
		}
		if n.Params != nil {
			fields = append(fields, n.Params.List...)
		}
		if n.Results != nil {
			fields = append(fields, n.Results.List...)
		}
		for _, field := range fields {
			for _, name := range field.Names {
				obj := name.Obj
				isTypeOrName := obj != nil && (obj.Kind == ast.Var || obj.Kind == ast.Typ)
				if !isTypeOrName {
					continue
				}

				id := obj.Name
				if ok, bt := w.isBuiltIn(id); ok {
					w.addFailure(name, fmt.Sprintf("redefinition of the built-in %s %s", bt, id))
				}
			}
		}
	case *ast.AssignStmt:
		for _, e := range n.Lhs {
			id, ok := e.(*ast.Ident)
			if !ok {
				continue
			}

			if ok, bt := w.isBuiltIn(id.Name); ok {
				var msg string
				switch bt {
				case "constant or variable":
					if n.Tok == token.DEFINE {
						msg = fmt.Sprintf("assignment creates a shadow of built-in identifier %s", id.Name)
					} else {
						msg = fmt.Sprintf("assignment modifies built-in identifier %s", id.Name)
					}
				default:
					msg = fmt.Sprintf("redefinition of the built-in %s %s", bt, id)
				}

				w.addFailure(n, msg)
			}
		}
	}

	return w
}

func (w *lintRedefinesBuiltinID) addFailure(node ast.Node, msg string) {
	w.onFailure(lint.Failure{
		Confidence: 1,
		Node:       node,
		Category:   lint.FailureCategoryLogic,
		Failure:    msg,
	})
}

func (w *lintRedefinesBuiltinID) isBuiltIn(id string) (r bool, builtInKind string) {
	if w.builtFunctions[id] {
		return true, "function"
	}

	if w.builtInConstAndVars[id] {
		return true, "constant or variable"
	}

	if w.builtInTypes[id] {
		return true, "type"
	}

	return false, ""
}
