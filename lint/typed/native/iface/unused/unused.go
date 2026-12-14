// Package unused is the unused analyzer of github.com/uudashr/iface v1.5.3, owned by vxc: it reports interfaces that nothing uses.
package unused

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

// New returns the unused analyzer, reporting interfaces that are not used in their own package.
func New(exclude string) *analysis.Analyzer {
	r := runner{exclude: exclude}

	analyzer := &analysis.Analyzer{
		Name:     "unused",
		Doc:      "Detects interfaces which are not used anywhere in the same package where they are defined. Exported interfaces are reported without a suggested fix, since they may be used by other packages.",
		Requires: []*analysis.Analyzer{inspect.Analyzer},
		Run:      r.run,
	}

	return analyzer
}

type ifaceEntry struct {
	ifaceName string
	ts        *ast.TypeSpec
	decl      *ast.GenDecl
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

	ifaces := make(map[*types.TypeName]ifaceEntry)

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

			_, ok = ts.Type.(*ast.InterfaceType)
			if !ok {
				continue
			}

			if directive.ShouldIgnore(ts.Doc, pass.Analyzer.Name) {
				continue
			}

			obj := pass.TypesInfo.Defs[ts.Name]

			typeName, ok := obj.(*types.TypeName)
			if !ok {
				continue
			}

			ifaces[typeName] = ifaceEntry{
				ifaceName: ts.Name.Name,
				ts:        ts,
				decl:      decl,
			}
		}
	})

	nodeFilter = []ast.Node{
		(*ast.Ident)(nil),
	}

	inspect.Preorder(nodeFilter, func(n ast.Node) {
		ident, ok := n.(*ast.Ident)
		if !ok {
			return
		}

		obj := pass.TypesInfo.Uses[ident]

		typeName, ok := obj.(*types.TypeName)
		if !ok {
			return
		}

		if _, ok := ifaces[typeName]; !ok {
			return
		}

		delete(ifaces, typeName)
	})

	for typeName, entry := range ifaces {
		ts := entry.ts
		decl := entry.decl

		msg := fmt.Sprintf("interface '%s' is declared but not used within the package", typeName.Name())

		diag := analysis.Diagnostic{
			Pos:     ts.Pos(),
			Message: msg,
		}

		if fix := removalFix(decl, ts, typeName); fix != nil {
			diag.SuggestedFixes = []analysis.SuggestedFix{*fix}
		}

		pass.Report(diag)
	}

	return nil, nil
}

func removalFix(decl *ast.GenDecl, ts *ast.TypeSpec, typeName *types.TypeName) *analysis.SuggestedFix {
	if typeName.Exported() {
		return nil
	}

	start, end := decl.Pos(), decl.End()
	doc := decl.Doc

	if len(decl.Specs) > 1 {
		start, end = ts.Pos(), ts.End()
		doc = ts.Doc
	}

	if doc != nil {
		start = doc.Pos()
	}

	return &analysis.SuggestedFix{
		Message: "Remove the unused interface declaration",
		TextEdits: []analysis.TextEdit{
			{
				Pos:     start,
				End:     end,
				NewText: []byte{},
			},
		},
	}
}
