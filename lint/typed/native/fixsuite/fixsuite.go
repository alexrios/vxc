// Package fixsuite defines the Go 1.27 cmd/fix analyzer suite using vxc's native analyzers.
package fixsuite

import (
	"cmp"
	"fmt"
	"slices"

	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typed/native/buildtag"
	"github.com/versatile-sh/vxc/lint/typed/native/hostport"
	"github.com/versatile-sh/vxc/lint/typed/native/inline"
	"github.com/versatile-sh/vxc/lint/typed/native/modernize"
)

// DefaultDisabledModernize returns the modernize sub-analyzers excluded from the default Go 1.27 cmd/fix suite.
func DefaultDisabledModernize() []string {
	return []string{"importcomment", "reflecttypeassert", "slicesclip"}
}

// Names returns the sorted names of the 26 default Go 1.27 cmd/fix analyzers.
func Names() []string {
	analyzers := Analyzers()
	out := make([]string, len(analyzers))
	for i, a := range analyzers {
		out[i] = a.Name
	}
	return out
}

// AllNames returns the sorted names of all selectable analyzers, including the extra modernize sub-analyzers.
func AllNames() []string {
	modNames := modernize.Names()
	out := make([]string, 0, 3+len(modNames))
	out = append(out, buildtag.Analyzer.Name, hostport.Analyzer.Name, inline.Analyzer.Name)
	out = append(out, modNames...)
	slices.Sort(out)
	return out
}

// Analyzers returns the 26 default Go 1.27 cmd/fix analyzers sorted by name for unitchecker.Main.
func Analyzers() []*analysis.Analyzer {
	mod := modernize.Without(DefaultDisabledModernize())
	out := make([]*analysis.Analyzer, 0, 3+len(mod))
	out = append(out, buildtag.Analyzer, hostport.Analyzer, inline.Analyzer)
	out = append(out, mod...)
	slices.SortFunc(out, func(a, b *analysis.Analyzer) int {
		return cmp.Compare(a.Name, b.Name)
	})
	return out
}

// Resolve translates per-analyzer flags into typed engine analyzer names and modernize disable entries.
func Resolve(flags map[string]bool) (typedNames []string, modernizeDisable []string, err error) {
	all := AllNames()
	flagKeys := make([]string, 0, len(flags))
	for name := range flags {
		flagKeys = append(flagKeys, name)
	}
	slices.Sort(flagKeys)
	anyEnabled := false
	for _, name := range flagKeys {
		if _, ok := slices.BinarySearch(all, name); !ok {
			return nil, nil, fmt.Errorf("unknown fix analyzer %q", name)
		}
		if flags[name] {
			anyEnabled = true
		}
	}

	disabledDefault := DefaultDisabledModernize()
	selected := func(name string) bool {
		if anyEnabled {
			return flags[name]
		}
		if v, ok := flags[name]; ok && !v {
			return false
		}
		return !slices.Contains(disabledDefault, name)
	}

	for _, name := range []string{buildtag.Analyzer.Name, hostport.Analyzer.Name, inline.Analyzer.Name} {
		if selected(name) {
			typedNames = append(typedNames, name)
		}
	}

	modNames := modernize.Names()
	modEnabled := false
	for _, name := range modNames {
		if selected(name) {
			modEnabled = true
		} else {
			modernizeDisable = append(modernizeDisable, name)
		}
	}
	if modEnabled {
		typedNames = append(typedNames, "modernize")
		slices.Sort(modernizeDisable)
	} else {
		modernizeDisable = nil
	}
	slices.Sort(typedNames)
	return typedNames, modernizeDisable, nil
}
