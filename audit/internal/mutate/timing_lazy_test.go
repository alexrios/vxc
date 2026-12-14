package mutate

import (
	"context"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/versatile-sh/vxc/audit/internal/golist"
	"github.com/versatile-sh/vxc/audit/report"
)

func TestTimingIsDeferredOnlyForABudgetedCoverRun(t *testing.T) {
	infos := []testInfo{{Name: "TestA"}}
	cases := []struct {
		name string
		opts Options
		want bool
	}{
		{"budgeted cover", Options{Selection: "cover", Deadline: time.Now().Add(time.Hour)}, true},
		{"no budget", Options{Selection: "cover"}, false},
		{"whole suite", Options{Selection: "all", Deadline: time.Now().Add(time.Hour)}, false},
		{"cache", Options{Selection: "cover", CacheDir: "c", Deadline: time.Now().Add(time.Hour)}, false},
		{"prune", Options{Selection: "cover", Prune: true, Deadline: time.Now().Add(time.Hour)}, false},
		{"serial", Options{Selection: "cover", Serial: true, Deadline: time.Now().Add(time.Hour)}, false},
	}
	for _, c := range cases {
		p := &pkgRun{opts: c.opts, infos: infos}
		if got := p.defersTiming(); got != c.want {
			t.Errorf("%s: defers %v, want %v", c.name, got, c.want)
		}
	}
}

func TestEnsureTimedMeasuresOnlyThePackageAndTheOwnersOfItsCoveringTests(t *testing.T) {
	mk := func(path string) *pkgRun {
		return &pkgRun{opts: Options{Deadline: time.Now().Add(time.Hour)}, untimed: true, pkg: golist.Package{ImportPath: path}}
	}
	a, b, c := mk("m/a"), mk("m/b"), mk("m/c")
	a.covering = [][]testID{{{Pkg: "m/b", Name: "TestB"}}}
	m := &modRun{opts: a.opts, pkgs: []*pkgRun{a, b, c}}
	for _, p := range m.pkgs {
		p.mod = m
	}
	timed := map[string]bool{}
	m.timer = func(_ context.Context, p *pkgRun) error { timed[p.pkg.ImportPath] = true; return nil }
	if err := m.ensureTimed(t.Context(), a); err != nil {
		t.Fatal(err)
	}
	if !timed["m/a"] || !timed["m/b"] || timed["m/c"] {
		t.Fatalf("timed %v, want a and b only", timed)
	}
	if a.untimed || b.untimed || !c.untimed {
		t.Fatalf("untimed a=%v b=%v c=%v", a.untimed, b.untimed, c.untimed)
	}
}

func TestEnsureTimedLeavesAPackagePastTheDeadlineUntouched(t *testing.T) {
	p := &pkgRun{opts: Options{Deadline: time.Now().Add(-time.Second)}, untimed: true}
	m := &modRun{opts: p.opts, pkgs: []*pkgRun{p}}
	p.mod = m
	if err := m.ensureTimed(t.Context(), p); err != nil {
		t.Fatal(err)
	}
	if !p.untimed {
		t.Fatal("a package past the deadline was measured")
	}
}

func lazyVerdicts(t *testing.T, lazy bool) map[string]report.Status {
	t.Helper()
	prev := lazyTiming
	lazyTiming = lazy
	t.Cleanup(func() { lazyTiming = prev })
	root, pkgs := loadFixtureDir(t, "testdata/budgetpair", "./...")
	res, err := Run(t.Context(), Options{Root: root, Jobs: 1, Selection: "cover", Deadline: time.Now().Add(10 * time.Minute)}, pkgs)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]report.Status{}
	for _, m := range res.Mutants {
		out[fmt.Sprintf("%s:%d:%d:%s", m.File, m.Line, m.Column, m.Replacement)] = m.Status
	}
	return out
}

func TestDeferredTimingKeepsEveryVerdict(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a fixture module")
	}
	eager, lazy := lazyVerdicts(t, false), lazyVerdicts(t, true)
	if len(eager) == 0 || !reflect.DeepEqual(eager, lazy) {
		t.Fatalf("eager %d mutants, lazy %d; verdicts differ", len(eager), len(lazy))
	}
}
