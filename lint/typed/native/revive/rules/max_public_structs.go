package rules

import (
	"errors"
	"fmt"
	"go/ast"

	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/lint"
)

// MaxPublicStructsRule limits exported struct declarations per file.
type MaxPublicStructsRule struct {
	max int64
}

const defaultMaxPublicStructs = 5

var _ lint.ConfigurableRule = (*MaxPublicStructsRule)(nil)

// Configure sets the maximum number of exported structs per file.
func (r *MaxPublicStructsRule) Configure(arguments lint.Arguments) error {
	if len(arguments) < 1 {
		r.max = defaultMaxPublicStructs
		return nil
	}

	maxStructs, ok := arguments[0].(int64)
	if !ok {
		return errors.New(`invalid value passed as argument number to the "max-public-structs" rule`)
	}
	r.max = maxStructs
	return nil
}

// Apply reports files with more exported structs than allowed.
func (r *MaxPublicStructsRule) Apply(file *lint.File, args lint.Arguments) []lint.Failure {
	return lint.RunVisitor(file, r, args)
}

// NewVisitor creates a visitor that counts exported structs and checks the limit after the walk.
func (r *MaxPublicStructsRule) NewVisitor(file *lint.File, _ lint.Arguments) (ast.Visitor, func() []lint.Failure) {
	var failures []lint.Failure

	if r.max < 1 {
		return nil, nil
	}

	fileAst := file.AST

	walker := &lintMaxPublicStructs{
		fileAst: fileAst,
		onFailure: func(failure lint.Failure) {
			failures = append(failures, failure)
		},
	}

	return walker, func() []lint.Failure {

		if walker.current > r.max {
			walker.onFailure(lint.Failure{
				Failure:    fmt.Sprintf("you have exceeded the maximum number (%d) of public struct declarations", r.max),
				Confidence: 1,
				Node:       fileAst,
				Category:   lint.FailureCategoryStyle,
			})
		}

		return failures
	}
}

// Name returns the revive rule name "max-public-structs".
func (*MaxPublicStructsRule) Name() string {
	return "max-public-structs"
}

type lintMaxPublicStructs struct {
	current   int64
	fileAst   *ast.File
	onFailure func(lint.Failure)
}

func (w *lintMaxPublicStructs) Visit(n ast.Node) ast.Visitor {
	if v, ok := n.(*ast.TypeSpec); ok && ast.IsExported(v.Name.Name) {
		if _, ok := v.Type.(*ast.StructType); ok {
			w.current++
		}
	}
	return w
}
