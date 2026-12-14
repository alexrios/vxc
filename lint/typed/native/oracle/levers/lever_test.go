package levers_test

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/versatile-sh/vxc/kit/cache"
	"github.com/versatile-sh/vxc/kit/port"
	"github.com/versatile-sh/vxc/lint/typed"
	"github.com/versatile-sh/vxc/lint/typed/internal/oracletest"
	"github.com/versatile-sh/vxc/lint/typedapi"
)

var nativeDeps, hostedDeps = cache.NewMemory(), cache.NewMemory()

func findings(t *testing.T, dir string, loader typed.Loader, store cache.Store, change func(*typed.Options)) typed.Result {
	t.Helper()
	as, err := typed.Select(selectedPorted(t))
	if err != nil {
		t.Fatal(err)
	}
	opts := typed.Options{Dir: dir, Patterns: []string{"./..."}, Analyzers: as, Loader: loader, Store: store, DepStore: nativeDeps, Levers: typed.AllLevers()}
	if change != nil {
		change(&opts)
	}
	res, err := typed.Run(t.Context(), opts)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func selectedPorted(tb testing.TB) []string {
	tb.Helper()
	return slices.DeleteFunc(typed.Ported(), func(n string) bool { return !oracletest.Selected(tb, n) })
}

func failedPackages(errs []error) int {
	pkgs := map[string]bool{}
	for _, err := range errs {
		if ae, ok := errors.AsType[*typed.AnalyzerError](err); ok {
			pkgs[ae.Package] = true
		} else {
			pkgs[err.Error()] = true
		}
	}
	return len(pkgs)
}

func analyzerFailures(t *testing.T, errs []error) []string {
	t.Helper()
	var failures []string
	for _, err := range errs {
		ae, ok := errors.AsType[*typed.AnalyzerError](err)
		if !ok {
			t.Fatalf("unexpected engine error: %v", err)
		}
		if p, ok := errors.AsType[*typedapi.AnalyzerPanicError](ae); ok {
			failures = append(failures, fmt.Sprintf("%s: %s: panic: %s", ae.Package, ae.Analyzer, p.Message))
		} else {
			failures = append(failures, fmt.Sprintf("%s: %s: error: %s", ae.Package, ae.Analyzer, ae.Err))
		}
	}
	slices.Sort(failures)
	return failures
}

func sameResult(t *testing.T, what string, got, want typed.Result) {
	t.Helper()
	sameFindings(t, what, got.Findings, want.Findings)
	if a, b := analyzerFailures(t, got.Errors), analyzerFailures(t, want.Errors); !slices.Equal(a, b) {
		t.Errorf("%s: analyzer failures %q, the native run has %q", what, a, b)
	}
}

func sameFindings(t *testing.T, what string, got, want []port.Finding) {
	t.Helper()
	bare := func(fs []port.Finding) []port.Finding {
		out := slices.Clone(fs)
		for i := range out {
			out[i].Seq = 0
		}
		slices.SortFunc(out, func(a, b port.Finding) int { return strings.Compare(fmt.Sprintf("%v", a), fmt.Sprintf("%v", b)) })
		return out
	}
	if !slices.Equal(bare(got), bare(want)) {
		t.Errorf("%s: %d findings, the native run has %d", what, len(got), len(want))
	}
}

func TestNativeAndHostedRunsAgree(t *testing.T) {
	t.Parallel()
	var total atomic.Int64
	for _, f := range oracletest.Fixtures(t) {
		if !oracletest.Selected(t, f.Check) {
			continue
		}
		t.Run(filepath.Join(f.Set, f.Check, f.Version), func(t *testing.T) {
			t.Parallel()
			dir, store := f.Module(t), cache.NewMemory()
			native := findings(t, dir, oracletest.Loader(t, dir), store, nil)
			hosted := findings(t, dir, oracletest.Loader(t, dir), store, func(o *typed.Options) {
				o.Analyzers, o.DepStore, o.Settings = oracletest.Hosted(o.Analyzers), hostedDeps, "hosted"
			})
			again := findings(t, dir, oracletest.Loader(t, dir), store, nil)
			sameResult(t, "every check hosted", hosted, native)
			sameResult(t, "the native run from the cache", again, native)
			if hosted.Stats.Checked == 0 {
				t.Error("the hosted run replayed the entries of the native run")
			}
			if failed := failedPackages(again.Errors); again.Stats.Checked != failed {
				t.Errorf("the second native run checked %d packages again, %d failed", again.Stats.Checked, failed)
			}
			total.Add(int64(len(native.Findings)))
		})
	}
	t.Cleanup(func() {
		if total.Load() == 0 && !t.Failed() {
			t.Error("no finding was compared")
		}
	})
}

func deprecatedUses(t *testing.T, dir string, store cache.Store, names []string, change func(*typed.Options)) typed.Result {
	t.Helper()
	as, err := typed.Select(names)
	if err != nil {
		t.Fatal(err)
	}
	opts := typed.Options{Dir: dir, Patterns: []string{"./use/..."}, Analyzers: as, Loader: oracletest.Loader(t, dir), Store: store, Levers: typed.AllLevers()}
	if change != nil {
		change(&opts)
	}
	res, err := typed.Run(t.Context(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Errors) > 0 {
		t.Fatalf("%d errors, first: %v", len(res.Errors), res.Errors[0])
	}
	res.Findings = slices.DeleteFunc(res.Findings, func(f port.Finding) bool { return f.Rule != "SA1019" })
	return res
}

func TestNativeFactsAnswerTheSameFromTheCacheAndForEveryLever(t *testing.T) {
	t.Parallel()
	if !oracletest.Selected(t, "SA1019") {
		t.Log("-oracle.rules leaves SA1019 out")
		return
	}
	f := oracletest.Fixture{Set: "extra", Check: "SA1019", Version: "go1.21", Dir: oracletest.Testdata("extra", "SA1019", "go1.21")}
	dir, store := f.Module(t), cache.NewMemory()
	hosted := deprecatedUses(t, dir, nil, []string{"SA1019"}, func(o *typed.Options) { o.Analyzers = oracletest.Hosted(o.Analyzers) })
	if len(hosted.Findings) == 0 {
		t.Fatal("the hosted SA1019 reports nothing on the fixture")
	}
	cold := deprecatedUses(t, dir, store, []string{"SA1019"}, nil)
	warm := deprecatedUses(t, dir, store, []string{"SA1019", "copylocks"}, nil)
	unscoped := deprecatedUses(t, dir, nil, []string{"SA1019"}, func(o *typed.Options) { o.Levers.ScopedFacts = false })
	sameFindings(t, "native, cold cache", cold.Findings, hosted.Findings)
	sameFindings(t, "native, the facts of the dependencies read from the cache", warm.Findings, hosted.Findings)
	sameFindings(t, "native, facts of every analyzer", unscoped.Findings, hosted.Findings)
	if warm.Stats.Hits == 0 || warm.Stats.Checked == 0 {
		t.Fatalf("the second run must replay the dependencies and check the roots again: %d hits, %d checked", warm.Stats.Hits, warm.Stats.Checked)
	}
}
