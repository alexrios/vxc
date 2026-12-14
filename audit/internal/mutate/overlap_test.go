package mutate

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/versatile-sh/vxc/audit/internal/golist"
)

func overlapPkg(path string, wall time.Duration) *pkgRun {
	return &pkgRun{pkg: golist.Package{ImportPath: path}, infos: []testInfo{{Name: "T", Wall: wall}}}
}

func TestCoveringTestersAreThePackageItselfAndTheTestersThatLinkIt(t *testing.T) {
	a, b, c, d := overlapPkg("m/a", 0), overlapPkg("m/b", 0), overlapPkg("m/c", 0), overlapPkg("m/d", 0)
	reach := map[*pkgRun]map[string]bool{
		a: {"m/a": true},
		b: {"m/b": true, "m/a": true},
		c: {"m/c": true},
	}
	need := coveringTesters([]*pkgRun{a, b}, []*pkgRun{a, b, c, d}, reach)
	if !reflect.DeepEqual(need[a], []*pkgRun{a, b, d}) {
		t.Fatalf("a needs %v", need[a])
	}
	if !reflect.DeepEqual(need[b], []*pkgRun{b, d}) {
		t.Fatalf("b needs %v", need[b])
	}
}

func runOverlap(t *testing.T, o *overlapRun, prepare ...*pkgRun) (order []string, remaining []int) {
	t.Helper()
	o.mutate = func(_ context.Context, p *pkgRun, left int) error {
		order = append(order, p.pkg.ImportPath)
		remaining = append(remaining, left)
		return nil
	}
	if err := o.pump(t.Context()); err != nil {
		t.Fatal(err)
	}
	for _, q := range prepare {
		o.prepared[q] = true
		if err := o.pump(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	return order, remaining
}

func TestAPackageStartsWhenItsOwnCoveringTestersAreReadyNotWhenEveryPackageIs(t *testing.T) {
	a, b, c := overlapPkg("m/a", time.Second), overlapPkg("m/b", time.Second), overlapPkg("m/c", time.Second/2)
	o := &overlapRun{
		need:     map[*pkgRun][]*pkgRun{a: {a}, b: {b, c}, c: {c}},
		tiers:    map[*pkgRun]int{},
		prepared: map[*pkgRun]bool{},
		pending:  []*pkgRun{a, b, c},
	}
	order, remaining := runOverlap(t, o, a, b, c)
	if want := []string{"m/a", "m/c", "m/b"}; !reflect.DeepEqual(order, want) {
		t.Fatalf("order %v, want %v", order, want)
	}
	if want := []int{3, 2, 1}; !reflect.DeepEqual(remaining, want) {
		t.Fatalf("remaining %v, want %v", remaining, want)
	}
	if len(o.pending) != 0 {
		t.Fatalf("pending %v", o.pending)
	}
}

func TestReadyPackagesRunCheapestFirstWithinATier(t *testing.T) {
	slow, fast := overlapPkg("m/slow", 9*time.Second), overlapPkg("m/fast", time.Second)
	o := &overlapRun{
		need:     map[*pkgRun][]*pkgRun{slow: {slow}, fast: {fast}},
		tiers:    map[*pkgRun]int{},
		prepared: map[*pkgRun]bool{slow: true, fast: true},
		pending:  []*pkgRun{slow, fast},
	}
	order, _ := runOverlap(t, o)
	if want := []string{"m/fast", "m/slow"}; !reflect.DeepEqual(order, want) {
		t.Fatalf("order %v, want %v", order, want)
	}
}

func TestAReadyPackageWaitsForAnUnreadyPackageOfAHigherTier(t *testing.T) {
	changed, cheap := overlapPkg("m/changed", 9*time.Second), overlapPkg("m/cheap", time.Second)
	o := &overlapRun{
		need:     map[*pkgRun][]*pkgRun{changed: {changed}, cheap: {cheap}},
		tiers:    map[*pkgRun]int{changed: 1},
		prepared: map[*pkgRun]bool{cheap: true},
		pending:  []*pkgRun{cheap, changed},
	}
	order, _ := runOverlap(t, o)
	if len(order) != 0 {
		t.Fatalf("started %v before the changed package was ready", order)
	}
	order, _ = runOverlap(t, o, changed)
	if want := []string{"m/changed", "m/cheap"}; !reflect.DeepEqual(order, want) {
		t.Fatalf("order %v, want %v", order, want)
	}
}

func TestOverlapIsOnlyForABudgetedCoverRunWithoutCacheOrScopedTests(t *testing.T) {
	deadline := time.Now().Add(time.Hour)
	cases := []struct {
		name string
		opts Options
		mod  func(*modRun)
		want bool
	}{
		{"budgeted cover", Options{Selection: "cover", OverlapPrep: true, Deadline: deadline}, nil, true},
		{"default is off", Options{Selection: "cover", Deadline: deadline}, nil, false},
		{"no budget", Options{Selection: "cover", OverlapPrep: true}, nil, false},
		{"whole suite", Options{Selection: "all", OverlapPrep: true, Deadline: deadline}, nil, false},
		{"cache", Options{Selection: "cover", OverlapPrep: true, CacheDir: "c", Deadline: deadline}, nil, false},
		{"prune", Options{Selection: "cover", OverlapPrep: true, Prune: true, Deadline: deadline}, nil, false},
		{"serial", Options{Selection: "cover", OverlapPrep: true, Serial: true, Deadline: deadline}, nil, false},
		{"each build", Options{Selection: "cover", OverlapPrep: true, EachBuild: true, Deadline: deadline}, nil, false},
		{"scoped tests", Options{Selection: "cover", OverlapPrep: true, Deadline: deadline}, func(m *modRun) { m.testScope = map[testID]bool{{Pkg: "m", Name: "T"}: true} }, false},
	}
	for _, c := range cases {
		m := &modRun{opts: c.opts}
		if c.mod != nil {
			c.mod(m)
		}
		if got := m.overlaps(); got != c.want {
			t.Errorf("%s: overlaps %v, want %v", c.name, got, c.want)
		}
	}
}
