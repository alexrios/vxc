package typed

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/rules/nonlatinliteral"
	"github.com/versatile-sh/vxc/lint/rules/slogstyle"
	"github.com/versatile-sh/vxc/lint/typed/errstring"
	"github.com/versatile-sh/vxc/lint/typed/govetflag"
	"github.com/versatile-sh/vxc/lint/typed/native"
	nativeconfig "github.com/versatile-sh/vxc/lint/typed/native/config"
	"github.com/versatile-sh/vxc/lint/typed/native/wrapcheck"
	"github.com/versatile-sh/vxc/lint/typed/native/zerologlint"
	"github.com/versatile-sh/vxc/lint/typed/noskipenv"
	"github.com/versatile-sh/vxc/lint/typedapi"
)

// Analyzer is an analyzer the engine can run; a package importing none of Imports (nil: any; ImportsFor: by settings)
// gets no finding. ConfigureAt builds the analyzer for a run in a workdir.
type Analyzer struct {
	*analysis.Analyzer
	Imports     []string
	ImportsFor  func(settings map[string]any) []string
	Linter      string
	Configure   func(settings map[string]any) (*analysis.Analyzer, error)
	ConfigureAt func(settings map[string]any, workdir string) (*analysis.Analyzer, error)
}

// Registry lists every analyzer vxlint can run, by name.
var Registry = registry()

// Members lists every registered analyzer of a linter (govet, staticcheck, versatile, an individual linter), sorted.
var Members = members()

// Groups names the analyzers a linter runs with no settings, as typedapi.Groups does.
var Groups = typedapi.Groups

var slogImports = []string{"log/slog"}

var vetImports = map[string][]string{"errorsas": {"errors"}, "lostcancel": {"context"}}

var linterImports = map[string][]string{
	"bodyclose": {"net/http"},
	"exptostd":  {"golang.org/x/exp/maps", "golang.org/x/exp/slices", "golang.org/x/exp/constraints"},
}

func registry() map[string]Analyzer {
	r := map[string]Analyzer{
		errstring.Analyzer.Name:   {Analyzer: errstring.Analyzer},
		noskipenv.Analyzer.Name:   {Analyzer: noskipenv.Analyzer, Imports: []string{"testing"}},
		nonlatinliteral.Name:      {Analyzer: nonlatinliteral.Analyzer, Linter: nonlatinliteral.Name, Configure: nonlatinliteral.Configure},
		wrapcheck.Analyzer.Name:   {Analyzer: wrapcheck.Analyzer, Linter: wrapcheck.Analyzer.Name, Configure: wrapcheck.Configure},
		slogstyle.Analyzer.Name:   {Analyzer: slogstyle.Analyzer, Imports: slogImports, ImportsFor: slogstyle.Imports, Linter: slogstyle.Analyzer.Name, Configure: slogstyle.Configure},
		zerologlint.Analyzer.Name: {Analyzer: zerologlint.Analyzer, Linter: zerologlint.Analyzer.Name},
	}
	for _, a := range native.Checks {
		r[a.Name] = Analyzer{Analyzer: a, Linter: a.Name, Imports: linterImports[a.Name]}
	}
	for _, l := range slices.Concat(native.Owned, native.Linters) {
		name := l.Analyzer.Name
		r[name] = Analyzer{Analyzer: l.Analyzer, Linter: name, Imports: linterImports[name], Configure: l.Configure, ConfigureAt: l.ConfigureAt}
	}
	for _, group := range []string{"govet", "staticcheck"} {
		for _, name := range typedapi.Members()[group] {
			a, ok := r[name]
			if !ok {
				continue
			}
			a.Linter = group
			if group == "govet" {
				a.Imports = vetImports[name]
				if a.Configure == nil {
					a.Configure = govetflag.For(a.Analyzer)
				}
			}
			r[name] = a
		}
	}
	return r
}

func members() map[string][]string {
	out := map[string][]string{}
	for n, a := range Registry {
		g := a.Linter
		if g == "" {
			g = "versatile"
		}
		out[g] = append(out[g], n)
	}
	for _, names := range out {
		sort.Strings(names)
	}
	return out
}

// Ported returns the names of the staticcheck checks and hosted linters that have a vxc-owned analyzer, in order.
func Ported() []string {
	out := make([]string, 0, len(native.Checks)+len(native.Linters))
	for _, a := range native.Checks {
		out = append(out, a.Name)
	}
	for _, l := range native.Linters {
		out = append(out, l.Analyzer.Name)
	}
	sort.Strings(out)
	return out
}

// Names returns the registered analyzer names in order.
func Names() []string {
	out := make([]string, 0, len(Registry))
	for n := range Registry {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// Select returns the analyzers named, a group's analyzers for its name (govet, staticcheck, versatile), all of them for
// "all", or an error naming an unknown one.
func Select(names []string) ([]Analyzer, error) {
	if slices.Contains(names, "all") {
		names = Names()
	}
	var expanded []string
	for _, n := range names {
		if g, ok := Groups()[n]; ok {
			expanded = append(expanded, g...)
		} else {
			expanded = append(expanded, n)
		}
	}
	var out []Analyzer
	for _, n := range expanded {
		a, ok := Registry[n]
		if !ok {
			return nil, fmt.Errorf("unknown typed analyzer %q; known: the groups govet, staticcheck and versatile, or one of %s", n, strings.Join(Names(), ", "))
		}
		if !slices.ContainsFunc(out, func(b Analyzer) bool { return b.Name == n }) {
			out = append(out, a)
		}
	}
	slices.SortFunc(out, func(a, b Analyzer) int { return strings.Compare(a.Name, b.Name) })
	return out, nil
}

func closure(as []*analysis.Analyzer) []*analysis.Analyzer {
	var out []*analysis.Analyzer
	seen := map[*analysis.Analyzer]bool{}
	var add func(*analysis.Analyzer)
	add = func(a *analysis.Analyzer) {
		if seen[a] {
			return
		}
		seen[a] = true
		for _, r := range a.Requires {
			add(r)
		}
		out = append(out, a)
	}
	for _, a := range as {
		add(a)
	}
	return out
}

func factAnalyzers(as []*analysis.Analyzer) []*analysis.Analyzer {
	var with []*analysis.Analyzer
	for _, a := range closure(as) {
		if len(a.FactTypes) > 0 {
			with = append(with, a)
		}
	}
	return closure(with)
}

func settingsFailure(name string, err error) error {
	code := 3
	if name == "revive" || strings.HasPrefix(name, "import") {
		code = 7
	}
	return &typedapi.ExitError{Code: code, Err: err}
}

// Configure builds the selected analyzers with their settings in the process working directory.
func Configure(as []Analyzer, settings map[string]map[string]any) ([]Analyzer, error) {
	return ConfigureAt(as, settings, "")
}

// ConfigureAt is Configure for a run in workdir: the native analyzers that name files relative to the working
// directory name them relative to workdir.
func ConfigureAt(as []Analyzer, settings map[string]map[string]any, workdir string) ([]Analyzer, error) {
	out := slices.Clone(as)
	for i, a := range out {
		s, named := settings[a.Name]
		var err error
		switch {
		case a.ConfigureAt != nil:
			out[i].Analyzer, err = a.ConfigureAt(s, workdir)
		case !named && a.Linter != "govet":
			continue
		case a.Configure == nil:
			return nil, fmt.Errorf("typed analyzer %s takes no settings", a.Name)
		default:
			out[i].Analyzer, err = a.Configure(s)
		}
		if err != nil {
			return nil, settingsFailure(a.Name, err)
		}
		if a.ImportsFor != nil && named {
			out[i].Imports = a.ImportsFor(s)
		}
	}
	if s, ok := settings["staticcheck"]; ok {
		st, err := typedapi.DecodeSettings[typedapi.StaticcheckSettings]("staticcheck", s)
		if err != nil {
			return nil, err
		}
		fixed := nativeconfig.Fixed(nativeconfig.Settings(st.Initialisms, st.DotImportWhitelist, st.HTTPStatusCodeWhitelist))
		for i, a := range out {
			if a.Linter == "staticcheck" {
				out[i].Analyzer = nativeconfig.With(a.Analyzer, fixed)
			}
		}
	}
	return out, nil
}
