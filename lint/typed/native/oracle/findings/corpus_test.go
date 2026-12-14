//go:build parity

package findings_test

import (
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/lint/typed"
	"github.com/versatile-sh/vxc/lint/typed/internal/oracletest"
	"github.com/versatile-sh/vxc/lint/typed/native"
)

const shown = 20

var checksWithNoStaticcheckTestData = []string{
	"appends", "asmdecl", "assign", "atomic", "atomicalign", "bools", "buildtag", "cgocall",
	"deepequalerrors", "defers", "directive", "errorsas", "fieldalignment", "framepointer", "hostport",
	"findcall", "httpmux", "httpresponse", "ifaceassert", "inline", "loopclosure", "nilerr", "nilfunc", "nilness", "noctx",
	"printf", "unsafeptr", "unusedwrite",
	"reflectvaluecompare", "shift", "sigchanyzer", "slog", "sortslice", "sqlclosecheck", "stdmethods",
	"stdversion", "stringintconv", "structtag", "tests", "timeformat", "unmarshal", "unreachable",
	"waitgroup", "wastedassign", "arangolint", "clickhouselint", "lostcancel", "forcetypeassert",
	"nilnesserr", "noinlineerr", "containedctx", "durationcheck", "errname", "tparallel",
}

func corpus(t *testing.T, dir string) {
	t.Run("default", func(t *testing.T) { corpusUnder(t, dir, "", only(oracletest.Ported())) })
	t.Run("dispatch", func(t *testing.T) { corpusUnder(t, dir, ".dispatch", only(dispatched())) })
	for _, v := range oracletest.Variants {
		t.Run(v.Name, func(t *testing.T) {
			if pairs := only(v.Pairs(t)); len(pairs) > 0 {
				corpusUnder(t, dir, "."+v.Name, pairs)
			}
		})
	}
}

// only keeps the pairs named in VX_ORACLE_ONLY, a comma-separated list, or all of them when it is unset.
func only(pairs []oracletest.Pair) []oracletest.Pair {
	names := os.Getenv("VX_ORACLE_ONLY")
	if names == "" {
		return pairs
	}
	return slices.DeleteFunc(slices.Clone(pairs), func(p oracletest.Pair) bool { return !slices.Contains(strings.Split(names, ","), p.Want.Name) })
}

func corpusUnder(t *testing.T, dir, label string, pairs []oracletest.Pair) {
	verdicts, res := oracletest.Compare(t, dir, typed.KitLoad{Environ: os.Environ()}, pairs)
	for _, name := range slices.Sorted(maps.Keys(verdicts)) {
		v := verdicts[name]
		for _, d := range v.Diffs[:min(shown, len(v.Diffs))] {
			t.Errorf("%s%s: %s", name, label, d)
		}
		t.Logf("%s%s: %d diagnostics compared, %d differences, %d facts", name, label, v.Compared, len(v.Diffs), v.Facts)
	}
	t.Logf("%d packages, %d analysed for findings, %d findings", res.Stats.Packages, res.Stats.Roots, len(res.Findings))
}

func TestPortedChecksMatchTheHostedOnesOnCorpora(t *testing.T) {
	root := os.Getenv("VX_CORPUS")
	if root == "" {
		t.Fatal("set VX_CORPUS to the directory that holds the corpus checkouts: cobra, etcd, prometheus, hugo, kubernetes")
	}
	for _, name := range oracletest.Corpora {
		t.Run(name, func(t *testing.T) { corpus(t, filepath.Join(root, name)) })
	}
}

func TestPortedChecksMatchTheHostedOnesOnTheGoTree(t *testing.T) {
	out, err := exec.CommandContext(t.Context(), "go", "env", "GOROOT").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range oracletest.GoRoot {
		t.Run(g.Name, func(t *testing.T) { corpus(t, filepath.Join(strings.TrimSpace(string(out)), g.Dir)) })
	}
}

func TestPortedChecksMatchTheHostedOnesOnAllTheTestDataOfUpstream(t *testing.T) {
	dirs, err := filepath.Glob(filepath.Join(oracletest.UpstreamModule(t), "*", "*", "testdata", "go*"))
	if err != nil || len(dirs) == 0 {
		t.Fatalf("no test data of upstream in the module cache (go mod download honnef.co/go/tools@v0.8.2): %v", err)
	}
	compared, own, unloaded := map[string]int{}, map[string]int{}, 0
	for _, d := range dirs {
		f := oracletest.Fixture{Set: "module cache", Check: filepath.Base(filepath.Dir(filepath.Dir(d))), Version: filepath.Base(d), Dir: d}
		verdicts, as := oracletest.Oracles(oracletest.Ported())
		dir := f.Module(t)
		if _, err := oracletest.Analyse(t, dir, f.Loader(t, dir), as); err != nil {
			unloaded++
			t.Logf("%s/%s not compared: %.200s", f.Check, f.Version, err.Error())
			continue
		}
		for name, v := range verdicts {
			for _, diff := range v.Diffs {
				t.Errorf("%s/%s: %s: %s", f.Check, f.Version, name, diff)
			}
			compared[name] += v.Compared
			if strings.EqualFold(name, f.Check) {
				own[name] += v.Compared
			}
		}
	}
	t.Logf("%d test data modules, %d not compared, diagnostics compared: %v", len(dirs), unloaded, compared)
	if unloaded > oracletest.KnownUnloaded {
		t.Errorf("%d test data modules not compared, %d expected (sa1019/go1.0 and sa5008/go1.0 import modules the cache lacks)", unloaded, oracletest.KnownUnloaded)
	}
	for _, a := range native.Checks {
		if !requiresOwnStaticcheckData(a.Name) {
			if own[a.Name] != 0 {
				t.Errorf("%s is listed as having no test data in the staticcheck module, compared %d on a directory of its name", a.Name, own[a.Name])
			}
			continue
		}
		if compared[a.Name] == 0 || own[a.Name] == 0 {
			t.Errorf("%s: %d diagnostics compared, %d on its own test data", a.Name, compared[a.Name], own[a.Name])
		}
	}
}

func requiresOwnStaticcheckData(name string) bool {
	return !slices.Contains(checksWithNoStaticcheckTestData, name)
}

func TestTheExemptionListsEveryCheckWithNoStaticcheckTestData(t *testing.T) {
	dirs, err := filepath.Glob(filepath.Join(oracletest.UpstreamModule(t), "*", "*", "testdata", "go*"))
	if err != nil || len(dirs) == 0 {
		t.Fatalf("no test data of upstream in the module cache (go mod download honnef.co/go/tools): %v", err)
	}
	withData := map[string]struct{}{}
	for _, d := range dirs {
		withData[strings.ToLower(filepath.Base(filepath.Dir(filepath.Dir(d))))] = struct{}{}
	}
	var want []string
	for _, a := range native.Checks {
		if _, ok := withData[strings.ToLower(a.Name)]; !ok {
			want = append(want, a.Name)
		}
	}
	slices.Sort(want)
	got := slices.Clone(checksWithNoStaticcheckTestData)
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("exemption %v, checks with no staticcheck test data %v", got, want)
	}
}
