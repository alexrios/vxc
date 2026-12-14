package rules

import (
	"fmt"
	"go/ast"
	"strings"

	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/astutils"
	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/lint"
)

// ForbiddenCallInWgGoRule checks callbacks passed to wg.Go for prohibited calls.
type ForbiddenCallInWgGoRule struct{}

// Apply reports calls such as wg.Done and panic inside wg.Go callbacks.
func (r *ForbiddenCallInWgGoRule) Apply(file *lint.File, args lint.Arguments) []lint.Failure {
	return lint.RunVisitor(file, r, args)
}

// NewVisitor creates a wg.Go callback checker for Go 1.25 and later.
func (r *ForbiddenCallInWgGoRule) NewVisitor(file *lint.File, _ lint.Arguments) (ast.Visitor, func() []lint.Failure) {
	if !file.Pkg.IsAtLeastGoVersion(lint.Go125) {
		return nil, nil
	}

	var failures []lint.Failure

	onFailure := func(failure lint.Failure) {
		failures = append(failures, failure)
	}

	w := &lintForbiddenCallInWgGo{
		onFailure: onFailure,
	}

	return &functionBodies{visitor: w}, func() []lint.Failure { return failures }
}

// Name returns the revive rule name "forbidden-call-in-wg-go".
func (*ForbiddenCallInWgGoRule) Name() string {
	return "forbidden-call-in-wg-go"
}

type lintForbiddenCallInWgGo struct {
	onFailure func(lint.Failure)
}

func (w *lintForbiddenCallInWgGo) Visit(node ast.Node) ast.Visitor {
	call, ok := node.(*ast.CallExpr)
	if !ok {
		return w
	}

	if !astutils.IsPkgDotName(call.Fun, "wg", "Go") {
		return w
	}

	if len(call.Args) != 1 {
		return nil
	}

	funcLit, ok := call.Args[0].(*ast.FuncLit)
	if !ok {
		return nil
	}

	var callee string

	forbiddenCallPicker := func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return false
		}

		if astutils.IsPkgDotName(call.Fun, "wg", "Done") ||
			astutils.IsIdent(call.Fun, "panic") ||
			astutils.IsPkgDotName(call.Fun, "log", "Panic") ||
			astutils.IsPkgDotName(call.Fun, "log", "Panicf") ||
			astutils.IsPkgDotName(call.Fun, "log", "Panicln") {
			callee = astutils.GoFmt(n)
			callee, _, _ = strings.Cut(callee, "(")
			return true
		}

		return false
	}

	forbiddenCall := astutils.SeekNode[*ast.CallExpr](funcLit.Body, forbiddenCallPicker)
	if forbiddenCall == nil {
		return nil
	}

	msg := fmt.Sprintf("do not call %s inside wg.Go", callee)
	w.onFailure(lint.Failure{
		Confidence: 1,
		Node:       forbiddenCall,
		Category:   lint.FailureCategoryErrors,
		Failure:    msg,
	})

	return nil
}
