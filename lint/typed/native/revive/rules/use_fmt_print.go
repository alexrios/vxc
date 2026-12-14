package rules

import (
	"fmt"
	"go/ast"
	"strings"

	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/astutils"
	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/lint"
)

// UseFmtPrintRule suggests fmt alternatives to the built-in print functions.
type UseFmtPrintRule struct{}

// Apply reports print and println calls and suggests writing to standard error with fmt.
func (r *UseFmtPrintRule) Apply(file *lint.File, args lint.Arguments) []lint.Failure {
	return lint.RunVisitor(file, r, args)
}

// NewVisitor returns the AST visitor and failure collector for "use-fmt-print".
func (r *UseFmtPrintRule) NewVisitor(file *lint.File, _ lint.Arguments) (ast.Visitor, func() []lint.Failure) {
	redefinesPrint, redefinesPrintln := r.analyzeRedefinitions(file.AST.Decls)

	var failures []lint.Failure
	onFailure := func(failure lint.Failure) {
		failures = append(failures, failure)
	}

	w := lintUseFmtPrint{onFailure, redefinesPrint, redefinesPrintln}
	return &w, func() []lint.Failure { return failures }
}

// Name returns the revive rule name "use-fmt-print".
func (*UseFmtPrintRule) Name() string {
	return "use-fmt-print"
}

type lintUseFmtPrint struct {
	onFailure        func(lint.Failure)
	redefinesPrint   bool
	redefinesPrintln bool
}

func (w *lintUseFmtPrint) Visit(node ast.Node) ast.Visitor {
	ce, ok := node.(*ast.CallExpr)
	if !ok {
		return w
	}

	id, ok := ce.Fun.(*ast.Ident)
	if !ok {
		return nil
	}

	name := id.Name
	switch name {
	case "print":
		if w.redefinesPrint {
			return nil
		}
	case "println":
		if w.redefinesPrintln {
			return nil
		}
	default:
		return nil
	}

	callArgs := w.callArgsAsStr(ce.Args)
	w.onFailure(lint.Failure{
		Confidence: 1,
		Node:       node,
		Category:   lint.FailureCategoryBadPractice,
		Failure:    fmt.Sprintf(`avoid using built-in function %q, replace it by "fmt.F%s(os.Stderr, %s)"`, name, name, callArgs),
	})

	return w
}

func (lintUseFmtPrint) callArgsAsStr(args []ast.Expr) string {
	strs := []string{}
	for _, expr := range args {
		strs = append(strs, astutils.GoFmt(expr))
	}

	return strings.Join(strs, ", ")
}

func (*UseFmtPrintRule) analyzeRedefinitions(decls []ast.Decl) (redefinesPrint, redefinesPrintln bool) {
	for _, decl := range decls {
		fnDecl, ok := decl.(*ast.FuncDecl)
		if !ok {
			continue
		}

		if fnDecl.Recv != nil {
			continue
		}

		switch fnDecl.Name.Name {
		case "print":
			redefinesPrint = true
		case "println":
			redefinesPrintln = true
		}
	}
	return redefinesPrint, redefinesPrintln
}
