package oracletest

import (
	"fmt"
	"slices"

	"github.com/versatile-sh/vxc/tools/staticcheck/quickfix"
	"github.com/versatile-sh/vxc/tools/staticcheck/simple"
	"github.com/versatile-sh/vxc/tools/staticcheck/staticcheck"
	"github.com/versatile-sh/vxc/tools/staticcheck/stylecheck"
	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/host"
	"github.com/versatile-sh/vxc/lint/typed"
	"github.com/versatile-sh/vxc/lint/typed/internal/checkexpr"
)

var hostedRegistry = func() map[string]typed.Analyzer {
	r := map[string]typed.Analyzer{}
	for _, a := range host.GovetPasses {
		r[a.Name] = typed.Analyzer{Analyzer: a, Linter: "govet", Configure: func(m map[string]any) (*analysis.Analyzer, error) { return host.ConfigureGovet(a, m) }}
	}
	for _, l := range host.Linters {
		r[l.Name] = typed.Analyzer{Analyzer: l.Analyzer, Linter: l.Name, Configure: l.Configure}
	}
	for _, a := range slices.Concat(staticcheck.Analyzers, simple.Analyzers, stylecheck.Analyzers, quickfix.Analyzers) {
		check := a.Analyzer
		switch check.Name {
		case "QF1005", "QF1011", "ST1023":
			check = checkexpr.Guard(check)
		}
		r[check.Name] = typed.Analyzer{Analyzer: check, Linter: "staticcheck"}
	}
	return r
}()

// Hosted returns the matching upstream analyzers with the same import filters.
func Hosted(as []typed.Analyzer) []typed.Analyzer {
	out := slices.Clone(as)
	for i, a := range as {
		h, ok := hostedRegistry[a.Name]
		if !ok || h.Analyzer == a.Analyzer {
			panic("no independent hosted analyzer for " + a.Name)
		}
		h.Imports = a.Imports
		out[i] = h
	}
	return out
}

// Configure builds both sides independently from the same settings.
func Configure(as []typed.Analyzer, settings map[string]map[string]any) ([]Pair, error) {
	want, err := typed.Configure(Hosted(as), settings)
	if err != nil {
		return nil, fmt.Errorf("hosted: %w", err)
	}
	got, err := typed.Configure(as, settings)
	if err != nil {
		return nil, fmt.Errorf("native: %w", err)
	}
	out := make([]Pair, len(as))
	for i, a := range got {
		if a.Analyzer == want[i].Analyzer {
			return nil, fmt.Errorf("%s has no native analyzer of its own", a.Name)
		}
		out[i] = Pair{Want: want[i].Analyzer, Got: a.Analyzer}
	}
	return out, nil
}
