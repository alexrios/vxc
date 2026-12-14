// Package identical is the identical analyzer of github.com/uudashr/iface v1.5.3, owned by vxc: it reports interfaces that are identical to another one.
package identical

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"strings"

	"github.com/versatile-sh/vxc/lint/typed/native/iface/internal/directive"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

// New returns the identical analyzer, reporting interfaces in a package that have identical methods or type constraints.
func New() *analysis.Analyzer {
	r := runner{}

	analyzer := &analysis.Analyzer{
		Name:     "identical",
		Doc:      "Detects interfaces within the same package that have identical methods or type constraints.",
		Requires: []*analysis.Analyzer{inspect.Analyzer},
		Run:      r.run,
	}

	return analyzer
}

type runner struct {
}

func (r *runner) run(pass *analysis.Pass) (interface{}, error) {
	inspect := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)

	ifaceDecls := make(map[string]token.Pos)
	ifaceTypes := make(map[string]*types.Interface)

	nodeFilter := []ast.Node{
		(*ast.GenDecl)(nil),
	}

	inspect.Preorder(nodeFilter, func(n ast.Node) {
		decl, ok := n.(*ast.GenDecl)
		if !ok {
			return
		}

		if decl.Tok != token.TYPE {
			return
		}

		if directive.ShouldIgnore(decl.Doc, pass.Analyzer.Name) {
			return
		}

		for _, spec := range decl.Specs {

			ts, ok := spec.(*ast.TypeSpec)
			if !ok {

				continue
			}

			if _, ok := ts.Type.(*ast.InterfaceType); !ok {
				continue
			}

			if directive.ShouldIgnore(ts.Doc, pass.Analyzer.Name) {
				continue
			}

			ifaceDecls[ts.Name.Name] = ts.Pos()

			obj := pass.TypesInfo.Defs[ts.Name]
			if obj == nil {
				continue
			}

			iface, ok := obj.Type().Underlying().(*types.Interface)
			if !ok {
				continue
			}

			ifaceTypes[ts.Name.Name] = iface
		}
	})

	identicals := make(map[string][]string)

	for name, typ := range ifaceTypes {
		for otherName, otherTyp := range ifaceTypes {
			if name == otherName {
				continue
			}

			if !types.Identical(typ, otherTyp) {
				continue
			}

			identicals[name] = append(identicals[name], otherName)
		}
	}

	for name, others := range identicals {
		slices.Sort(others)
		otherNames := strings.Join(others, ", ")
		pass.Reportf(ifaceDecls[name], "interface '%s' contains identical methods or type constraints with another interface, causing redundancy (see: %s)", name, otherNames)
	}

	return nil, nil
}
