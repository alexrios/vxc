package rules

import (
	"go/ast"

	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/lint"
	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/typeparams"
)

// MarshalReceiverRule checks receiver types on marshaling and unmarshaling methods.
type MarshalReceiverRule struct{}

// Name returns the revive rule name "marshal-receiver".
func (*MarshalReceiverRule) Name() string {
	return "marshal-receiver"
}

// Apply reports pointer receivers on marshal methods and value receivers on unmarshal methods.
func (*MarshalReceiverRule) Apply(file *lint.File, _ lint.Arguments) []lint.Failure {
	var failures []lint.Failure

	for _, decl := range file.AST.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Recv == nil || len(fn.Recv.List) == 0 {
			continue
		}

		name := fn.Name.Name
		qualifiedName := typeparams.ReceiverType(fn) + "." + name
		isMarshal := isMarshalMethod(name)
		isUnmarshal := !isMarshal && isUnmarshalMethod(name)
		if !isMarshal && !isUnmarshal {
			continue
		}

		recv := fn.Recv.List[0]
		_, isPtr := recv.Type.(*ast.StarExpr)

		var msg string
		switch {
		case isMarshal && isPtr:
			msg = " method should use a value receiver, not a pointer receiver"
		case isUnmarshal && !isPtr:
			msg = " method should use a pointer receiver, not a value receiver"
		default:
			continue
		}

		failures = append(failures, lint.Failure{
			Node:       decl,
			Confidence: 1,
			Category:   lint.FailureCategoryBadPractice,
			Failure:    qualifiedName + msg,
		})
	}

	return failures
}

func isMarshalMethod(name string) bool {
	switch name {
	case "MarshalJSON", "MarshalText", "MarshalYAML":
		return true
	default:
		return false
	}
}

func isUnmarshalMethod(name string) bool {
	switch name {
	case "UnmarshalJSON", "UnmarshalText", "UnmarshalYAML":
		return true
	default:
		return false
	}
}
