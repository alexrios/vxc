package typed

import (
	"testing"

	"github.com/versatile-sh/vxc/lint/coverage"
)

func TestEveryAnalyzerOfASyntaxModeLinterRunsOnAPackageThatDoesNotCompile(t *testing.T) {
	inv, err := coverage.Load()
	if err != nil {
		t.Fatal(err)
	}
	syntax := map[string]bool{}
	for _, l := range inv.Linters {
		syntax[l.Name] = l.Load == "Syntax"
	}
	for name, a := range Registry {
		if !syntax[name] && !syntax[a.Linter] {
			continue
		}
		if !syntaxOnly()[a.Name] {
			t.Errorf("%s (linter %q) is syntax-mode in golangci-lint, but analyzer %s is skipped on an ill-typed package", name, a.Linter, a.Name)
		}
	}
}
