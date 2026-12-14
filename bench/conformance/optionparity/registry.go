package optionparity

import (
	"github.com/versatile-sh/vxc/lint/typed"
	"github.com/versatile-sh/vxc/lint/typed/native"
)

// Ported names the golangci-lint linters implemented by the native registry.
func Ported() map[string]bool {
	out := map[string]bool{}
	for _, name := range typed.Ported() {
		out[linterOf(name)] = true
	}
	for _, l := range native.Owned {
		out[linterOf(l.Analyzer.Name)] = true
	}
	return out
}

func linterOf(analyzer string) string {
	if l := typed.Registry[analyzer].Linter; l != "" {
		return l
	}
	return analyzer
}
