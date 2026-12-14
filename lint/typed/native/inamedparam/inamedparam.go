// Package inamedparam is the inamedparam analyzer of github.com/macabu/inamedparam v0.2.0, owned by vxc: it reports
// interface methods with unnamed parameters, with golangci-lint's skip-single-param setting.
package inamedparam

import (
	"go/ast"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"

	"github.com/versatile-sh/vxc/lint/typedapi"
)

// Analyzer reports the interface method parameters without a name, with the default settings.
var Analyzer = newAnalyzer(false)

// Configure builds the analyzer from a linters.settings.inamedparam entry.
func Configure(m map[string]any) (*analysis.Analyzer, error) {
	s, err := typedapi.DecodeSettings[typedapi.InamedparamSettings]("inamedparam", m)
	if err != nil {
		return nil, err
	}
	return newAnalyzer(s.SkipSingleParam), nil
}

func newAnalyzer(skipSingleParam bool) *analysis.Analyzer {
	return &analysis.Analyzer{
		Name:     "inamedparam",
		Doc:      "reports interfaces with unnamed method parameters",
		Requires: []*analysis.Analyzer{inspect.Analyzer},
		Run: func(pass *analysis.Pass) (any, error) {
			return run(pass, skipSingleParam)
		},
	}
}

func run(pass *analysis.Pass, skipSingleParam bool) (any, error) {
	insp := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)
	insp.Preorder([]ast.Node{&ast.InterfaceType{}}, func(n ast.Node) {
		interfaceType, ok := n.(*ast.InterfaceType)
		if !ok || interfaceType == nil || interfaceType.Methods == nil {
			return
		}
		for _, method := range interfaceType.Methods.List {
			interfaceFunc, ok := method.Type.(*ast.FuncType)
			if !ok || interfaceFunc == nil || interfaceFunc.Params == nil {
				continue
			}
			if len(method.Names) == 0 {
				continue
			}
			methodName := method.Names[0].Name
			if skipSingleParam && len(interfaceFunc.Params.List) == 1 {
				continue
			}
			for _, param := range interfaceFunc.Params.List {
				if param.Names == nil {
					var builtParamType string
					switch paramType := param.Type.(type) {
					case *ast.SelectorExpr:
						if ident := paramType.X.(*ast.Ident); ident != nil {
							builtParamType += ident.Name + "."
						}
						builtParamType += paramType.Sel.Name
					case *ast.Ident:
						builtParamType = paramType.Name
					}
					if builtParamType != "" {
						pass.Reportf(param.Pos(), "interface method %v must have named param for type %v", methodName, builtParamType)
					} else {
						pass.Reportf(param.Pos(), "interface method %v must have all named params", methodName)
					}
				}
			}
		}
	})
	return nil, nil
}
