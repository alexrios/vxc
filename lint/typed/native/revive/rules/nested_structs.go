package rules

import (
	"go/ast"

	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/lint"
)

// NestedStructs discourages struct definitions nested within other structs.
type NestedStructs struct{}

// Apply reports inline struct types nested in struct declarations.
func (r *NestedStructs) Apply(file *lint.File, args lint.Arguments) []lint.Failure {
	return lint.RunVisitor(file, r, args)
}

// NewVisitor returns the AST visitor and failure collector for "nested-structs".
func (r *NestedStructs) NewVisitor(file *lint.File, _ lint.Arguments) (ast.Visitor, func() []lint.Failure) {
	var failures []lint.Failure

	walker := &lintNestedStructs{
		onFailure: func(failure lint.Failure) {
			failures = append(failures, failure)
		},
	}

	return walker, func() []lint.Failure { return failures }
}

// Name returns the revive rule name "nested-structs".
func (*NestedStructs) Name() string {
	return "nested-structs"
}

type lintNestedStructs struct {
	onFailure func(lint.Failure)
}

func (l *lintNestedStructs) Visit(n ast.Node) ast.Visitor {
	if v, ok := n.(*ast.StructType); ok {
		ls := &lintStruct{l.onFailure}
		ast.Walk(ls, v.Fields)
	}

	return l
}

type lintStruct struct {
	onFailure func(lint.Failure)
}

func (l *lintStruct) Visit(n ast.Node) ast.Visitor {
	switch s := n.(type) {
	case *ast.StructType:
		l.fail(s)
		return nil
	case *ast.ArrayType:
		if _, ok := s.Elt.(*ast.StructType); ok {
			l.fail(s)
		}
		return nil
	case *ast.ChanType:
		return nil
	case *ast.MapType:
		return nil
	default:
		return l
	}
}

func (l *lintStruct) fail(n ast.Node) {
	l.onFailure(lint.Failure{
		Failure:    "no nested structs are allowed",
		Category:   lint.FailureCategoryStyle,
		Node:       n,
		Confidence: 1,
	})
}
