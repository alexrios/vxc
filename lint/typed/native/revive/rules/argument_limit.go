package rules

import (
	"errors"
	"fmt"
	"go/ast"

	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/lint"
)

// ArgumentsLimitRule limits the number of parameters per function.
type ArgumentsLimitRule struct {
	max int
}

const defaultArgumentsLimit = 8

var _ lint.ConfigurableRule = (*ArgumentsLimitRule)(nil)

// Configure sets the maximum number of parameters.
func (r *ArgumentsLimitRule) Configure(arguments lint.Arguments) error {
	if len(arguments) < 1 {
		r.max = defaultArgumentsLimit
		return nil
	}

	maxArguments, ok := arguments[0].(int64)
	if !ok {
		return errors.New(`invalid value passed as argument number to the "argument-limit" rule`)
	}
	r.max = int(maxArguments)
	return nil
}

// Apply reports functions whose parameter count exceeds the limit.
func (r *ArgumentsLimitRule) Apply(file *lint.File, _ lint.Arguments) []lint.Failure {
	var failures []lint.Failure

	for _, decl := range file.AST.Decls {
		funcDecl, ok := decl.(*ast.FuncDecl)
		if !ok {
			continue
		}

		numParams := 0
		for _, l := range funcDecl.Type.Params.List {
			numParams += len(l.Names)
		}

		if numParams <= r.max {
			continue
		}

		failures = append(failures, lint.Failure{
			Confidence: 1,
			Failure:    fmt.Sprintf("maximum number of arguments per function exceeded; max %d but got %d", r.max, numParams),
			Node:       funcDecl.Type,
			Category:   lint.FailureCategoryMaintenance,
		})
	}

	return failures
}

// Name returns the revive rule name "argument-limit".
func (*ArgumentsLimitRule) Name() string {
	return "argument-limit"
}
