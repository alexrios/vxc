package rules

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"strings"
	"sync"

	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/lint"
)

// EpochNamingRule requires Unix timestamp names to indicate their units.
type EpochNamingRule struct{}

// Apply reports variables whose suffix does not match the timestamp unit.
func (r *EpochNamingRule) Apply(file *lint.File, args lint.Arguments) []lint.Failure {
	return lint.RunVisitor(file, r, args)
}

// NewVisitor returns the AST visitor and failure collector for "epoch-naming".
func (r *EpochNamingRule) NewVisitor(file *lint.File, _ lint.Arguments) (ast.Visitor, func() []lint.Failure) {
	var failures []lint.Failure

	walker := lintEpochNaming{
		file: file,
		onFailure: func(failure lint.Failure) {
			failures = append(failures, failure)
		},
	}

	return &walker, func() []lint.Failure { return failures }
}

// Name returns the revive rule name "epoch-naming".
func (*EpochNamingRule) Name() string {
	return "epoch-naming"
}

type lintEpochNaming struct {
	file      *lint.File
	onFailure func(lint.Failure)
}

var epochUnits = sync.OnceValue(func() map[string][]string {
	return map[string][]string{
		"Unix":      {"Sec", "Second", "Seconds"},
		"UnixMilli": {"Milli", "Ms"},
		"UnixMicro": {"Micro", "Microsecond", "Microseconds", "Us"},
		"UnixNano":  {"Nano", "Ns"},
	}
})

func (w *lintEpochNaming) Visit(node ast.Node) ast.Visitor {
	switch v := node.(type) {
	case *ast.ValueSpec:

		valuesLen := len(v.Values)
		for i, name := range v.Names {
			if i >= valuesLen {
				break
			}

			w.check(name, v.Values[i])
		}
	case *ast.AssignStmt:

		if v.Tok != token.DEFINE && v.Tok != token.ASSIGN {
			return w
		}

		rhsLen := len(v.Rhs)

		for i, lhs := range v.Lhs {
			if i >= rhsLen {
				break
			}
			ident, ok := lhs.(*ast.Ident)
			if !ok || ident.Name == "_" {
				continue
			}
			w.check(ident, v.Rhs[i])
		}
	}

	return w
}

func (w lintEpochNaming) check(name *ast.Ident, value ast.Expr) {
	call, ok := value.(*ast.CallExpr)
	if !ok {
		return
	}

	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return
	}

	receiverType := w.file.Pkg.TypeOf(selector.X)
	if receiverType == nil {
		return
	}
	if !isTime(receiverType) {
		return
	}

	methodName := selector.Sel.Name
	suffixes, ok := epochUnits()[methodName]
	if !ok {
		return
	}

	varName := name.Name
	if !hasAnySuffix(varName, suffixes) {
		w.onFailure(lint.Failure{
			Confidence: 0.9,
			Node:       name,
			Category:   lint.FailureCategoryNaming,
			Failure:    fmt.Sprintf("var %s should have one of these suffixes: %s", varName, strings.Join(suffixes, ", ")),
		})
	}
}

func isTime(typ types.Type) bool {
	named, ok := typ.(*types.Named)
	if !ok {
		return false
	}

	obj := named.Obj()
	if obj == nil {
		return false
	}

	pkg := obj.Pkg()
	return pkg != nil && pkg.Path() == "time" && obj.Name() == "Time"
}

func hasAnySuffix(s string, suffixes []string) bool {
	lowerName := strings.ToLower(s)
	for _, suffix := range suffixes {
		if strings.HasSuffix(lowerName, strings.ToLower(suffix)) {
			return true
		}
	}
	return false
}
