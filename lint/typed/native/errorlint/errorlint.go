// Package errorlint is vxc's own port of the errorlint analyzer of codeberg.org/polyfloyd/go-errorlint (MIT), with the findings, messages, suggested fixes and settings of golangci-lint's errorlint.
// It reports error comparisons, error type assertions and type switches on errors, and fmt.Errorf calls that do not wrap an error.
package errorlint

import (
	"go/ast"
	"go/types"
	"sort"

	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typedapi"
)

// Analyzer is errorlint with golangci-lint's default settings.
var Analyzer, _ = newAnalyzer(typedapi.ErrorlintSettings{})

// Configure builds the analyzer from the linters.settings.errorlint entry of the configuration.
func Configure(m map[string]any) (*analysis.Analyzer, error) {
	s, err := typedapi.DecodeSettings[typedapi.ErrorlintSettings]("errorlint", m)
	if err != nil {
		return nil, err
	}
	return newAnalyzer(s)
}

type settings struct {
	errorf, errorfMulti, asserts, comparison bool
	allow                                    *allowList
}

func newAnalyzer(s typedapi.ErrorlintSettings) (*analysis.Analyzer, error) {
	c := settings{
		errorf:      orDefault(s.Errorf, true),
		errorfMulti: orDefault(s.ErrorfMulti, true),
		asserts:     orDefault(s.Asserts, true),
		comparison:  orDefault(s.Comparison, true),
		allow:       newAllowList(s),
	}
	return &analysis.Analyzer{
		Name: "errorlint",
		Doc:  "reports error comparisons, assertions and fmt.Errorf calls that break on wrapped errors, with golangci-lint's errorlint settings",
		Run:  func(pass *analysis.Pass) (any, error) { return run(pass, c), nil },
	}, nil
}

func orDefault(b *bool, def bool) bool {
	if b == nil {
		return def
	}
	return *b
}

func run(pass *analysis.Pass, c settings) any {
	var lints []analysis.Diagnostic
	info := newTypesInfoExt(pass)
	if c.comparison {
		lints = append(lints, c.allow.filter(info, lintErrorComparisons(info))...)
	}
	if c.asserts {
		lints = append(lints, lintErrorTypeAssertions(info)...)
	}
	if c.errorf {
		lints = append(lints, lintFmtErrorfCalls(pass.Fset, *pass.TypesInfo, c.errorfMulti)...)
	}
	sort.Sort(byPosition(lints))
	for _, d := range lints {
		pass.Report(d)
	}
	return nil
}

type byPosition []analysis.Diagnostic

func (l byPosition) Len() int           { return len(l) }
func (l byPosition) Swap(i, j int)      { l[i], l[j] = l[j], l[i] }
func (l byPosition) Less(i, j int) bool { return l[i].Pos < l[j].Pos }

type typesInfoExt struct {
	*analysis.Pass
	nodeParent           map[ast.Node]ast.Node
	identifiersForObject map[types.Object][]*ast.Ident
}

func newTypesInfoExt(pass *analysis.Pass) *typesInfoExt {
	nodeParent := map[ast.Node]ast.Node{}
	for _, file := range pass.Files {
		stack := []ast.Node{file}
		ast.Inspect(file, func(n ast.Node) bool {
			nodeParent[n] = stack[len(stack)-1]
			if n == nil {
				stack = stack[:len(stack)-1]
			} else {
				stack = append(stack, n)
			}
			return true
		})
	}
	identifiersForObject := map[types.Object][]*ast.Ident{}
	for node, obj := range pass.TypesInfo.Defs {
		identifiersForObject[obj] = append(identifiersForObject[obj], node)
	}
	for node, obj := range pass.TypesInfo.Uses {
		identifiersForObject[obj] = append(identifiersForObject[obj], node)
	}
	return &typesInfoExt{Pass: pass, nodeParent: nodeParent, identifiersForObject: identifiersForObject}
}

func (info *typesInfoExt) containingFuncDecl(node ast.Node) *ast.FuncDecl {
	for parent := info.nodeParent[node]; ; parent = info.nodeParent[parent] {
		if _, ok := parent.(*ast.File); ok {
			break
		}
		if fun, ok := parent.(*ast.FuncDecl); ok {
			return fun
		}
	}
	return nil
}
