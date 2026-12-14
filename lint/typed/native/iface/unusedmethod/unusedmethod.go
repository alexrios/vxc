// Package unusedmethod is the unusedmethod analyzer of github.com/uudashr/iface v1.5.3, owned by vxc: it reports interface methods that no caller uses.
package unusedmethod

import (
	"fmt"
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

// New returns the unusedmethod analyzer, reporting interface methods that are never used in their own package.
func New(exclude string) *analysis.Analyzer {
	r := runner{exclude: exclude}

	analyzer := &analysis.Analyzer{
		Name:     "unusedmethod",
		Doc:      "Detects interface methods that are never used anywhere in the same package where they are defined. A method is considered used only when invoked or referenced through a value of the interface type; merely implementing the interface does not count as a use. Exported methods are reported without a suggested fix, since they may be used by other packages.",
		Requires: []*analysis.Analyzer{inspect.Analyzer},
		Run:      r.run,
	}

	return analyzer
}

type methodEntry struct {
	ifaceName string
	field     *ast.Field
}

type runner struct {
	exclude string
}

func (r *runner) run(pass *analysis.Pass) (any, error) {
	var excludes []string

	if r.exclude != "" {
		for _, pkg := range strings.Split(r.exclude, ",") {
			if p := strings.TrimSpace(pkg); p != "" {
				excludes = append(excludes, p)
			}
		}
	}

	if slices.Contains(excludes, pass.Pkg.Path()) {
		return nil, nil
	}

	inspect := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)

	unusedMethods := make(map[*types.Func]methodEntry)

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

			ifaceType, ok := ts.Type.(*ast.InterfaceType)
			if !ok {
				continue
			}

			if directive.ShouldIgnore(ts.Doc, pass.Analyzer.Name) {
				continue
			}

			for _, field := range ifaceType.Methods.List {
				switch field.Type.(type) {
				case *ast.FuncType:
					name := field.Names[0]
					obj := pass.TypesInfo.Defs[name]

					if directive.ShouldIgnore(field.Doc, pass.Analyzer.Name) {
						continue
					}

					if directive.ShouldIgnore(field.Comment, pass.Analyzer.Name) {
						continue
					}

					if fn, ok := obj.(*types.Func); ok {
						unusedMethods[fn.Origin()] = methodEntry{
							ifaceName: ts.Name.Name,
							field:     field,
						}
					}
				default:

				}
			}
		}
	})

	nodeFilter = []ast.Node{
		(*ast.SelectorExpr)(nil),
	}

	inspect.Preorder(nodeFilter, func(n ast.Node) {

		selExp, ok := n.(*ast.SelectorExpr)
		if !ok {
			return
		}

		sel, ok := pass.TypesInfo.Selections[selExp]
		if !ok {
			return
		}

		fn, ok := sel.Obj().(*types.Func)
		if !ok {
			return
		}

		delete(unusedMethods, fn.Origin())
	})

	for fn, entry := range unusedMethods {

		msg := fmt.Sprintf("method '%s()' is declared on interface '%s' but not used within the package", fn.Name(), entry.ifaceName)

		diag := analysis.Diagnostic{
			Pos:     entry.field.Pos(),
			Message: msg,
		}

		if fix := removalFix(entry.field); fix != nil {
			diag.SuggestedFixes = []analysis.SuggestedFix{*fix}
		}

		pass.Report(diag)
	}

	return nil, nil
}

func removalFix(field *ast.Field) *analysis.SuggestedFix {
	if field.Names[0].IsExported() {
		return nil
	}

	pos := field.Pos()
	if doc := field.Doc; doc != nil {
		pos = doc.Pos()
	}

	end := field.End()
	if comment := field.Comment; comment != nil {
		end = comment.End()
	}

	return &analysis.SuggestedFix{
		Message: "Remove the unused method",
		TextEdits: []analysis.TextEdit{
			{
				Pos:     pos,
				End:     end,
				NewText: []byte{},
			},
		},
	}
}
