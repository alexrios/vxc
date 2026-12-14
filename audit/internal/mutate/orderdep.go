package mutate

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"

	"github.com/versatile-sh/vxc/audit/internal/golist"
	"github.com/versatile-sh/vxc/audit/report"
)

const orderDependentHint = "start the resource inside the test or in TestMain and release it with t.Cleanup; never rely on a server or port another test leaves running"

// OrderDependentFindings turns the order-dependent tests a prune found into findings located in their test files.
func OrderDependentFindings(root string, pkgs []golist.Package, m *report.Mutation) []report.Finding {
	if m == nil || m.Prune == nil {
		return nil
	}
	var out []report.Finding
	for _, d := range m.Prune.OrderDependent {
		file, line := locateTest(root, pkgs, d)
		out = append(out, report.Finding{
			Rule:     report.RuleOrderDependent,
			Name:     "order-dependent-test",
			Severity: report.Warning,
			File:     file,
			Line:     line,
			Column:   1,
			Test:     d.Test,
			Message:  d.Test + " depends on " + strings.Join(d.Providers, ", ") + " running before it",
			Hint:     orderDependentHint,
			Evidence: d.Evidence,
		})
	}
	return out
}

func locateTest(root string, pkgs []golist.Package, d report.OrderDependent) (string, int) {
	for _, p := range pkgs {
		if p.ImportPath != d.Package {
			continue
		}
		for _, name := range append(append([]string{}, p.TestGoFiles...), p.XTestGoFiles...) {
			path := filepath.Join(p.Dir, name)
			if line := funcLine(path, d.Test); line > 0 {
				rel, err := filepath.Rel(root, path)
				if err != nil {
					rel = path
				}
				return filepath.ToSlash(rel), line
			}
		}
	}
	return d.Package, 1
}

func funcLine(path, name string) int {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
	if err != nil {
		return 0
	}
	for _, decl := range f.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv == nil && fn.Name.Name == name {
			return fset.Position(fn.Pos()).Line
		}
	}
	return 0
}
