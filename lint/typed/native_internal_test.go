package typed

import (
	"slices"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/host"
	"github.com/versatile-sh/vxc/lint/typed/native"
	"github.com/versatile-sh/vxc/lint/typed/native/ir/buildir"
)

func requiresIR(a *analysis.Analyzer, seen map[*analysis.Analyzer]bool) bool {
	if a == buildir.Analyzer {
		return true
	}
	if seen[a] {
		return false
	}
	seen[a] = true
	return slices.ContainsFunc(a.Requires, func(r *analysis.Analyzer) bool { return requiresIR(r, seen) })
}

func buildsUpstreamIR(a *analysis.Analyzer, seen map[*analysis.Analyzer]bool) bool {
	if a.Name == buildir.Analyzer.Name && a != buildir.Analyzer {
		return true
	}
	if seen[a] {
		return false
	}
	seen[a] = true
	return slices.ContainsFunc(a.Requires, func(r *analysis.Analyzer) bool { return buildsUpstreamIR(r, seen) })
}

func TestNoDefaultRunBuildsStaticchecksOwnIR(t *testing.T) {
	all, err := Select(Names())
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range all {
		if buildsUpstreamIR(a.Analyzer, map[*analysis.Analyzer]bool{}) {
			t.Errorf("%s builds staticcheck's own IR", a.Name)
		}
		if requiresIR(a.Analyzer, map[*analysis.Analyzer]bool{}) != buildsIR(a.Analyzer) {
			t.Errorf("incorrect IR dependency for %s", a.Name)
		}
	}
}

func TestTheFactOnlyIRAnalyzersHaveNamesNoOtherIRAnalyzerTakes(t *testing.T) {
	var roots []*analysis.Analyzer
	for _, r := range Registry {
		roots = append(roots, r.Analyzer)
	}
	for _, l := range native.Linters {
		roots = append(roots, l.Analyzer)
	}
	var building []*analysis.Analyzer
	for _, a := range closure(roots) {
		if a != buildir.Analyzer && buildsIR(a) {
			building = append(building, a)
		}
	}
	for _, f := range irFactOnly {
		if !slices.Contains(building, f) {
			t.Errorf("the fact-only %s builds no IR or is not reachable from the registry", f.Name)
		}
		pair := Registry[f.Name]
		for _, a := range building {
			if a.Name == f.Name && !slices.Contains(irFactOnly, a) && a != pair.Analyzer {
				t.Errorf("%s is the name of a fact-only IR analyzer and of another analyzer that builds an IR, whose bodies a dependency would skip", f.Name)
			}
		}
	}
}

func TestEveryPortedCheckIsRegisteredDirectly(t *testing.T) {
	if len(native.Checks) == 0 {
		t.Fatal("no ported check is registered")
	}
	for _, a := range native.Checks {
		r, ok := Registry[a.Name]
		if !ok || r.Linter == "" || r.Analyzer != a {
			t.Errorf("%s: the registry does not run this port", a.Name)
		}
	}
	for _, l := range native.Linters {
		r, ok := Registry[l.Analyzer.Name]
		if !ok || r.Linter != l.Analyzer.Name && r.Linter != "govet" || r.Analyzer != l.Analyzer || r.Configure == nil {
			t.Errorf("%s: the registry does not run this port with its settings", l.Analyzer.Name)
		}
	}
	if got := Ported(); len(got) != len(native.Checks)+len(native.Linters) || !slices.IsSorted(got) {
		t.Errorf("Ported() = %v for %d checks and %d linters", got, len(native.Checks), len(native.Linters))
	}
}

func TestSettingsConfigureTheNativeAnalyzer(t *testing.T) {
	name := "unparam"
	as, err := Select([]string{name})
	if err != nil {
		t.Fatal(err)
	}
	got, err := Configure(as, map[string]map[string]any{name: {"check-exported": true}})
	if err != nil {
		t.Fatal(err)
	}
	if got[0].Analyzer == Registry[name].Analyzer || as[0].Analyzer != Registry[name].Analyzer {
		t.Fatal("settings must create a new analyzer and leave the default in place")
	}
	if _, err := Configure(as, map[string]map[string]any{name: {"nope": true}}); err == nil {
		t.Fatal("an unknown setting was accepted")
	}
	noSettings := slices.Clone(as)
	noSettings[0].Configure = nil
	if _, err := Configure(noSettings, map[string]map[string]any{name: {"check-exported": true}}); err == nil || !strings.Contains(err.Error(), "takes no settings") {
		t.Fatalf("a native analyzer without settings was given settings: %v", err)
	}
}

func TestGovetSettingsOnAPortedPassBehaveAsOnTheHostedOne(t *testing.T) {
	passes := slices.Clone(native.Checks)
	for _, l := range native.Linters {
		passes = append(passes, l.Analyzer)
	}
	for _, a := range passes {
		if Registry[a.Name].Linter != "govet" {
			continue
		}
		t.Run(a.Name, func(t *testing.T) {
			as, err := Select([]string{a.Name})
			if err != nil {
				t.Fatal(err)
			}
			hosted := slices.Clone(as)
			i := slices.IndexFunc(host.GovetPasses, func(h *analysis.Analyzer) bool { return h.Name == a.Name })
			if i < 0 {
				t.Fatal("missing hosted pass")
			}
			h := host.GovetPasses[i]
			hosted[0].Analyzer = h
			hosted[0].Configure = func(m map[string]any) (*analysis.Analyzer, error) { return host.ConfigureGovet(h, m) }
			for _, s := range []map[string]any{{}, {"nope": true}} {
				settings := map[string]map[string]any{a.Name: s}
				want, wantErr := Configure(hosted, settings)
				got, gotErr := Configure(as, settings)
				if (wantErr == nil) != (gotErr == nil) || (wantErr != nil && wantErr.Error() != gotErr.Error()) {
					t.Fatalf("settings %v: hosted error %v, native error %v", s, wantErr, gotErr)
				}
				if gotErr == nil && (got[0].Analyzer != a || want[0].Analyzer != h || a == h) {
					t.Fatalf("settings %v: the port or the hosted pass was dropped", s)
				}
			}
		})
	}
}
