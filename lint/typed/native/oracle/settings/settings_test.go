package settings_test

import (
	"maps"
	"os"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	upstream "github.com/versatile-sh/vxc/tools/staticcheck/config"
	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typed"
	"github.com/versatile-sh/vxc/lint/typed/internal/oracletest"
	"github.com/versatile-sh/vxc/lint/typed/native"
	"github.com/versatile-sh/vxc/lint/typed/native/config"
)

func configured() []string {
	var out []string
	for _, a := range native.Checks {
		if slices.Contains(a.Requires, config.Analyzer) {
			out = append(out, a.Name)
		}
	}
	return out
}

func outsideTheCache(t *testing.T, dir string) {
	t.Helper()
	if cache, err := os.UserCacheDir(); err == nil && strings.HasPrefix(dir, cache) {
		t.Fatalf("%s is under the user cache directory %s, where staticcheck reads no staticcheck.conf: set TMPDIR elsewhere", dir, cache)
	}
}

func TestTheConfigLayoutsAreReadAsUpstreamReadsThem(t *testing.T) {
	t.Parallel()
	f := oracletest.Fixture{Set: "extra", Check: "config", Version: "go1.21", Dir: oracletest.Testdata("extra", "config", "go1.21")}
	dir := f.Module(t)
	outsideTheCache(t, dir)
	var mu sync.Mutex
	seen := map[string]*config.Config{}
	probe := typed.Analyzer{Linter: "staticcheck", Analyzer: &analysis.Analyzer{
		Name:     "configprobe",
		Doc:      "compares the configuration both loaders give a package",
		Requires: []*analysis.Analyzer{config.Analyzer, upstream.Analyzer},
		Run: func(pass *analysis.Pass) (any, error) {
			ours, theirs := pass.ResultOf[config.Analyzer].(*config.Config), pass.ResultOf[upstream.Analyzer].(*upstream.Config)
			want := config.Config{Checks: theirs.Checks, Initialisms: theirs.Initialisms, DotImportWhitelist: theirs.DotImportWhitelist, HTTPStatusCodeWhitelist: theirs.HTTPStatusCodeWhitelist}
			if !reflect.DeepEqual(*ours, want) {
				t.Errorf("%s: %#v, upstream %#v", pass.Pkg.Path(), *ours, want)
			}
			mu.Lock()
			seen[strings.TrimPrefix(pass.Pkg.Path(), "example.com/")] = ours
			mu.Unlock()
			return nil, nil
		},
	}}
	oracletest.Run(t, dir, oracletest.Loader(t, dir), []typed.Analyzer{probe})
	def := config.Default()
	root := append(slices.Clone(def.Initialisms), "ROOT")
	want := map[string][]string{
		"root": root, "a": append(append([]string{"FOO"}, root...), "FOO"), "a/b": append(append([]string{"FOO"}, root...), "FOO"), "a/b/c": {},
		"d": root, "e": root, "f": root, "g": root, "h": append(slices.Clone(root), "TS"), "moved": {"MOVED"}, "moved/conf": {"MOVED"}, "lib": root,
	}
	for pkg, initialisms := range want {
		got, ok := seen[pkg]
		if !ok {
			t.Errorf("%s was not analysed", pkg)
			continue
		}
		if !slices.Equal(got.Initialisms, initialisms) {
			t.Errorf("%s: initialisms %q, want %q", pkg, got.Initialisms, initialisms)
		}
	}
	if got := seen["f"].HTTPStatusCodeWhitelist; !slices.Equal(got, []string{"404"}) {
		t.Errorf("f: http_status_code_whitelist %q", got)
	}
	if got := seen["a/b/c"].DotImportWhitelist; len(got) != 2*len(def.DotImportWhitelist)+2 {
		t.Errorf("a/b/c: dot_import_whitelist %q", got)
	}
}

var settingsVariants = []oracletest.Variant{
	{Name: "initialisms", Settings: map[string]map[string]any{"staticcheck": {"initialisms": []any{"ID", "ROOT", "inherit"}}}},
	{Name: "dot-import-whitelist", Settings: map[string]map[string]any{"staticcheck": {"dot-import-whitelist": []any{"fmt"}}}},
	{Name: "http-status-code-whitelist", Settings: map[string]map[string]any{"staticcheck": {"http-status-code-whitelist": []any{"418", "201"}}}},
	{Name: "empty", Settings: map[string]map[string]any{"staticcheck": {"initialisms": []any{}, "dot-import-whitelist": []any{}, "http-status-code-whitelist": []any{}}}},
	{Name: "checks", Settings: map[string]map[string]any{"staticcheck": {"checks": []any{"-ST1003"}}}},
}

func TestStaticcheckSettingsReachTheHostedAndTheNativeChecksAlike(t *testing.T) {
	names := configured()
	if len(names) == 0 {
		t.Fatal("no native check reads the configuration")
	}
	names = slices.DeleteFunc(names, func(n string) bool { return !oracletest.Selected(t, n) })
	if len(names) == 0 {
		t.Log("-oracle.rules leaves out every check that reads the configuration")
		return
	}
	as, err := typed.Select(names)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := oracletest.Configure(as, nil); err != nil {
			t.Error(err)
		}
	})
	sets := map[string]bool{"config": true}
	for _, n := range names {
		sets[n] = true
	}
	for _, v := range settingsVariants {
		t.Run(v.Name, func(t *testing.T) {
			pairs, err := oracletest.Configure(as, v.Settings)
			if err != nil {
				t.Fatal(err)
			}
			sc, err := typed.StaticcheckFor(v.Settings)
			if err != nil {
				t.Fatal(err)
			}
			for i, a := range pairs {
				if slices.Contains(a.Got.Requires, config.Analyzer) {
					t.Fatalf("%s still reads staticcheck.conf under linters.settings", a.Got.Name)
				}
				pairs[i].Staticcheck = sc
			}
			compared := 0
			for _, f := range oracletest.Fixtures(t) {
				if !sets[f.Check] {
					continue
				}
				verdicts := f.CompareAs(t, pairs, false)
				f.RecordedAll(t, "."+v.Name, verdicts)
				for name, vd := range verdicts {
					for _, d := range vd.Diffs {
						t.Errorf("%s %s: %s", f.Dir, name, d)
					}
					compared += vd.Compared
				}
			}
			if compared == 0 {
				t.Fatal("nothing was compared")
			}
			t.Logf("%d diagnostics compared", compared)
		})
	}
}

var govetSettingsVariants = []oracletest.Variant{
	{Name: "whitelist-off", Settings: map[string]map[string]any{"composites": {"whitelist": false}}},
	{Name: "strict", Settings: map[string]map[string]any{"shadow": {"strict": true}}},
	{Name: "funcs", Settings: map[string]map[string]any{"unusedresult": {"funcs": []any{"example.com/typeparams/userdefs.MustUse", "errors.New", "fmt.Errorf", "fmt.Sprintf", "fmt.Sprint"}}}},
	{Name: "stringmethods", Settings: map[string]map[string]any{"unusedresult": {"stringmethods": []any{"Error"}}}},
	{Name: "subtest", Settings: map[string]map[string]any{"testinggoroutine": {"subtest": true}}},
	{Name: "warn-funcs", Settings: map[string]map[string]any{"printf": {"funcs": []any{"Warn", "Warnf"}}}},
	{Name: "println", Settings: map[string]map[string]any{"findcall": {"name": "println"}}},
}

func TestGovetSettingsReachTheHostedAndTheNativePassesAlike(t *testing.T) {
	for _, v := range govetSettingsVariants {
		t.Run(v.Name, func(t *testing.T) {
			names := slices.Sorted(maps.Keys(v.Settings))
			if !slices.ContainsFunc(names, func(n string) bool { return oracletest.Selected(t, n) }) {
				t.Logf("-oracle.rules leaves out %v", names)
				return
			}
			as, err := typed.Select(names)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if _, err := oracletest.Configure(as, nil); err != nil {
					t.Error(err)
				}
			})
			pairs, err := oracletest.Configure(as, v.Settings)
			if err != nil {
				t.Fatal(err)
			}
			compared, changed := 0, false
			for _, f := range oracletest.Fixtures(t) {
				if !slices.Contains(names, f.Check) || f.Flags != "" {
					continue
				}
				verdicts := f.CompareAs(t, pairs, false)
				f.RecordedAll(t, "."+v.Name, verdicts)
				for name, vd := range verdicts {
					for _, d := range vd.Diffs {
						t.Errorf("%s %s: %s", f.Dir, name, d)
					}
					compared += vd.Compared
					changed = changed || !slices.Equal(slices.Sorted(slices.Values(vd.Hosted)), defaultRecord(t, f, name))
				}
			}
			if compared == 0 {
				t.Fatal("nothing was compared")
			}
			if !changed {
				t.Error("the setting changed nothing the hosted pass reports on its test data")
			}
			t.Logf("%d diagnostics compared", compared)
		})
	}
}

func defaultRecord(t *testing.T, f oracletest.Fixture, name string) []string {
	t.Helper()
	data, err := os.ReadFile(oracletest.Testdata("recorded", f.Set, f.Check, f.Version+".txt"))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, l := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		if rest, ok := strings.CutPrefix(l, name+" "); ok {
			out = append(out, rest)
		}
	}
	return out
}
