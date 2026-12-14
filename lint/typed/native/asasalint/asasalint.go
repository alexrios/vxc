// Package asasalint is the asasalint analyzer of github.com/alingse/asasalint v0.0.11, owned by vxc: it reports a []any
// passed as the single variadic any argument of a function, with golangci-lint's asasalint settings.
package asasalint

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/printer"
	"go/token"
	"go/types"
	"regexp"
	"sync"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"

	"github.com/versatile-sh/vxc/lint/typedapi"
)

const builtinExclusions = `^(fmt|log|logger|t|)\.(Print|Fprint|Sprint|Fatal|Panic|Error|Warn|Warning|Info|Debug|Log)(|f|ln)$`

// Analyzer is asasalint with golangci-lint's default settings.
var Analyzer, _ = New(typedapi.AsasalintSettings{})

// New returns the analyzer with golangci-lint's asasalint settings; the built-in exclusions are on unless
// use-builtin-exclusions is false.
func New(s typedapi.AsasalintSettings) (*analysis.Analyzer, error) {
	useBuiltin := s.UseBuiltinExclusions == nil || *s.UseBuiltinExclusions
	var custom []*regexp.Regexp
	for _, e := range s.Exclude {
		if e == "" {
			continue
		}
		re, err := regexp.Compile(e)
		if err != nil {
			return nil, err
		}
		custom = append(custom, re)
	}
	excludes := sync.OnceValue(func() []*regexp.Regexp {
		if !useBuiltin {
			return custom
		}
		return append([]*regexp.Regexp{regexp.MustCompile(builtinExclusions)}, custom...)
	})
	return &analysis.Analyzer{
		Name: "asasalint",
		Doc:  "check for pass []any as any in variadic func(...any)",
		Run: func(pass *analysis.Pass) (any, error) {
			inspectorInfo := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)
			res := excludes()
			inspectorInfo.Preorder([]ast.Node{(*ast.CallExpr)(nil)}, func(n ast.Node) {
				check(pass, res, n)
			})
			return nil, nil
		},
		Requires: []*analysis.Analyzer{inspect.Analyzer},
	}, nil
}

// Configure builds the analyzer from the linters.settings.asasalint entries of the configuration.
func Configure(m map[string]any) (*analysis.Analyzer, error) {
	s, err := typedapi.DecodeSettings[typedapi.AsasalintSettings]("asasalint", m)
	if err != nil {
		return nil, err
	}
	return New(s)
}

func check(pass *analysis.Pass, excludes []*regexp.Regexp, n ast.Node) {
	caller, ok := n.(*ast.CallExpr)
	if !ok {
		return
	}
	if caller.Ellipsis != token.NoPos {
		return
	}
	if len(caller.Args) == 0 {
		return
	}

	fnName, err := funcName(pass.Fset, caller)
	if err != nil {
		return
	}
	for _, exclude := range excludes {
		if exclude.MatchString(fnName) {
			return
		}
	}

	fnType := pass.TypesInfo.TypeOf(caller.Fun)
	if !isSliceAnyVariadicFuncType(fnType) {
		return
	}

	fnSign := fnType.(*types.Signature)
	if len(caller.Args) != fnSign.Params().Len() {
		return
	}

	lastArg := caller.Args[len(caller.Args)-1]
	if !isSliceAnyType(pass.TypesInfo.TypeOf(lastArg)) {
		return
	}

	pass.Report(analysis.Diagnostic{
		Pos:      lastArg.Pos(),
		End:      lastArg.End(),
		Message:  fmt.Sprintf("pass []any as any to func %s %s", fnName, fnType.String()),
		Category: "asasalint",
	})
}

func funcName(fset *token.FileSet, caller *ast.CallExpr) (string, error) {
	buf := new(bytes.Buffer)
	if err := printer.Fprint(buf, fset, caller.Fun); err != nil {
		return "", fmt.Errorf("unable to print node at %s: %w", fset.Position(caller.Fun.Pos()), err)
	}
	return buf.String(), nil
}

func isSliceAnyVariadicFuncType(typ types.Type) bool {
	fnSign, ok := typ.(*types.Signature)
	if !ok || !fnSign.Variadic() {
		return false
	}
	params := fnSign.Params()
	return isSliceAnyType(params.At(params.Len() - 1).Type())
}

func isSliceAnyType(typ types.Type) bool {
	sliceType, ok := typ.(*types.Slice)
	if !ok {
		return false
	}
	elemType, ok := sliceType.Elem().(*types.Interface)
	if !ok {
		return false
	}
	return elemType.NumMethods() == 0
}
