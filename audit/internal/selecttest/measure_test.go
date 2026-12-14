package selecttest

import (
	"math"
	"slices"
	"testing"
)

func failedRun(failed ...testKeyed) timedRun {
	o := runOutcome{failed: map[testKeyed]bool{}, present: map[testKeyed]bool{}}
	for _, k := range failed {
		o.failed[k] = true
		o.present[k] = true
	}
	return timedRun{out: o}
}

func TestChangedOutcomesIgnoresFlakyAndAbsent(t *testing.T) {
	a, b, c := testKeyed{"p", "TestA"}, testKeyed{"p", "TestB"}, testKeyed{"p", "TestC"}
	before := []timedRun{failedRun(b), failedRun(b, c)}
	after := []timedRun{failedRun(a, c), failedRun(a, c), failedRun(a, c)}
	diff, flaky := changedOutcomes(before, after)
	if !diff[a] || diff[b] || diff[c] || len(diff) != 1 {
		t.Fatalf("diff = %v, want only TestA", diff)
	}
	if flaky != 1 {
		t.Fatalf("flaky = %d, want 1", flaky)
	}
}

func TestMissingReportsUnselectedChangedTests(t *testing.T) {
	diff := map[testKeyed]bool{{"p", "TestA"}: true, {"p", "TestB"}: true, {"q", ""}: true}
	sel := selection{res: Result{Tests: []Choice{{Package: "p", Name: "TestA"}}}}
	got := missing(diff, sel)
	if want := []string{"p.TestB", "q."}; !slices.Equal(got, want) {
		t.Fatalf("missing = %v, want %v", got, want)
	}
	if got := missing(diff, selection{all: true}); got != nil {
		t.Fatalf("a full selection misses %v", got)
	}
}

func TestTestRegexJoinsEscapedNames(t *testing.T) {
	if got, want := testRegex([]string{"TestB", "TestA", "TestB"}), "^(TestA|TestB)$"; got != want {
		t.Fatalf("testRegex = %q, want %q", got, want)
	}
}

func TestPercentileInterpolates(t *testing.T) {
	v := []float64{4, 1, 3, 2}
	if got := percentile(v, 0.5); math.Abs(got-2.5) > 1e-9 {
		t.Fatalf("median = %v, want 2.5", got)
	}
	if got := percentile(v, 0.9); math.Abs(got-3.7) > 1e-9 {
		t.Fatalf("p90 = %v, want 3.7", got)
	}
}

func TestParseRunKeepsTopLevelOutcomes(t *testing.T) {
	out := []byte(`{"Action":"pass","Package":"p","Test":"TestA"}
{"Action":"fail","Package":"p","Test":"TestB/sub"}
{"Action":"fail","Package":"p","Test":"TestB"}
{"Action":"fail","Package":"q"}
`)
	o := parseRun(out)
	if o.failed[testKeyed{"p", "TestA"}] || !o.failed[testKeyed{"p", "TestB"}] || !o.failed[testKeyed{"q", ""}] || len(o.failed) != 2 {
		t.Fatalf("failed = %v", o.failed)
	}
}

func TestEstimatePredictsParallelWall(t *testing.T) {
	m := Map{Packages: []Package{
		{Path: "a", BuildMS: 100, StartupMS: 10, Tests: []Test{{Name: "TestA", WallMS: 110}, {Name: "TestB", WallMS: 210}}},
		{Path: "b", BuildMS: 100, StartupMS: 10, Tests: []Test{{Name: "TestC", WallMS: 10}}},
	}}
	res := Result{Tests: []Choice{{Package: "a", Name: "TestA"}}}
	full, sel := Estimate(m, res, 2)
	if full != 500 || sel != 300 {
		t.Fatalf("Estimate = %d, %d, want 500, 300", full, sel)
	}
}

func TestPrunedTestsComeBackWhenTheirCodeChanged(t *testing.T) {
	if !specificReasons([]string{"covers changed a.go:1-2"}) || !specificReasons([]string{"test TestX changed in x_test.go"}) {
		t.Fatal("specific reasons not recognised")
	}
	if specificReasons([]string{"test file changed: x_test.go", "changed lines outside covered blocks: a.go", "non-Go file changed: r.md"}) {
		t.Fatal("coarse reasons treated as specific")
	}
	sel := selection{res: Result{Tests: []Choice{{Package: "p", Name: "T1", Reasons: []string{"covers changed a.go:1-1"}}}}}
	if prunedAway(sel, testKeyed{"p", "T1"}) || !prunedAway(sel, testKeyed{"p", "T2"}) {
		t.Fatal("prunedAway wrong")
	}
}

func TestBestSavingNeedsRoomToSkipWork(t *testing.T) {
	one := Map{Packages: []Package{{Path: "a", BuildMS: 100, Tests: []Test{{Name: "TestA", WallMS: 20}}}}}
	if got := BestSaving(one, 4); got != 20 {
		t.Fatalf("BestSaving of a one-test package = %d, want 20", got)
	}
	two := Map{Packages: []Package{
		{Path: "a", BuildMS: 100, Tests: []Test{{Name: "TestA", WallMS: 20}}},
		{Path: "b", BuildMS: 500, Tests: []Test{{Name: "TestB", WallMS: 20}}},
	}}
	if got := BestSaving(two, 1); got <= 0 {
		t.Fatalf("BestSaving of two packages = %d, want > 0", got)
	}
}
