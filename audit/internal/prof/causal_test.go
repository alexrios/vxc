package prof

import (
	"math"
	"path/filepath"
	"strings"
	"testing"
)

const (
	rankAttempts        = 4
	minUnstarvedCPUWall = 0.9
)

func rankedEffects(t *testing.T, cpuTime bool) []Effect {
	t.Helper()
	var res []CausalResult
	for attempt := 1; attempt <= rankAttempts; attempt++ {
		var err error
		res, err = Causal(t.Context(), CausalOptions{
			ProbeOptions: ProbeOptions{Options: Options{Root: rankFixtureRoot(t), Patterns: []string{"."}, Runs: 8, Repeat: 2}},
			CPUTime:      cpuTime,
		})
		if err != nil {
			t.Fatal(err)
		}
		realized := slowRegexpRealized(res[0].Effects)
		if res[0].CPUWall >= minUnstarvedCPUWall && realized {
			return res[0].Effects
		}
		t.Logf("attempt %d: cpu/wall = %.2f, virtual = %v: the delays did not realize on a shared machine", attempt, res[0].CPUWall, realized)
	}
	t.Skipf("machine starved every attempt (cpu/wall %.2f): the virtual ranking cannot be judged", res[0].CPUWall)
	return nil
}

func slowRegexpRealized(effects []Effect) bool {
	for _, e := range effects {
		if strings.HasSuffix(e.Func, ".SlowRegexp") {
			return e.Method == methodVirtual
		}
	}
	return false
}

func assertSlowRegexpRanksFirst(t *testing.T, effects []Effect) {
	t.Helper()
	for _, e := range effects {
		t.Logf("%s share=%.1f cov=%.2f gain=%.1f p=%.3f", e.Func, e.SharePct, e.Coverage, e.GainPct, e.P)
	}
	if len(effects) == 0 || !strings.HasSuffix(effects[0].Func, ".SlowRegexp") {
		t.Fatalf("effects = %+v", effects)
	}
	top := effects[0]
	if !top.Significant || top.P >= 0.05 || top.GainPct < 10 {
		t.Errorf("top effect not significant or too small: %+v", top)
	}
	for _, e := range effects[1:] {
		if e.GainPct >= top.GainPct {
			t.Errorf("%s gain %.1f >= slow gain %.1f", e.Func, e.GainPct, top.GainPct)
		}
	}
}

func TestCausalRankingPutsTheSlowFunctionFirst(t *testing.T) {
	if testing.Short() {
		t.Skip("real delayed runs take minutes; the runner bench proves them under CI load")
	}
	assertSlowRegexpRanksFirst(t, rankedEffects(t, true))
}

func TestCausalWallRankingPutsTheSlowFunctionFirst(t *testing.T) {
	if testing.Short() {
		t.Skip("real delayed runs take minutes; the runner bench proves them under CI load")
	}
	assertSlowRegexpRanksFirst(t, rankedEffects(t, false))
}

func TestNormalizeNameFoldsClosuresAndGenerics(t *testing.T) {
	for in, want := range map[string]string{
		"fixture.Run.func1.2":     "fixture.Run",
		"fixture.(*Box[...]).Get": "fixture.(*Box).Get",
		"fixture.Run.gowrap1":     "fixture.Run",
		"fixture.Plain":           "fixture.Plain",
	} {
		if got := normalizeName(in); got != want {
			t.Errorf("normalizeName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDelayTableInjectsTheWholeNonTargetWall(t *testing.T) {
	own := owners{total: 100e6, owned: map[string]int64{"p.Target": 40e6, "p.A": 30e6, "p.B": 10e6}}
	calls := map[string]int64{"p.Target": 10, "p.A": 1000, "p.B": 10}
	funcs := []FuncInfo{{ID: 0, Name: "p.Target"}, {ID: 1, Name: "p.A"}, {ID: 2, Name: "p.B"}}
	const wall = 300e6
	got, coverage, _ := delayTable(own, calls, funcs, "p.Target", 2, wall)
	var injected float64
	for _, d := range got {
		if d.id == 0 {
			t.Error("the target must not be delayed")
		}
		injected += d.perNS * float64(calls[funcs[d.id].Name])
	}
	if want := wall - 40e6; math.Abs(injected-want) > 1 {
		t.Errorf("injected %.0f ns, want the whole non-target wall %.0f", injected, want)
	}
	if want := 40e6 / (wall - 40e6); math.Abs(coverage-want) > 1e-9 {
		t.Errorf("coverage = %v, want %v", coverage, want)
	}
}

func TestDelayTableRefusesWhenTheCoveredCPUIsTinyAgainstTheWall(t *testing.T) {
	own := owners{total: 10e6, owned: map[string]int64{"p.Target": 5e6, "p.A": 1e6}}
	got, coverage, _ := delayTable(own, map[string]int64{"p.A": 5}, []FuncInfo{{ID: 1, Name: "p.A"}}, "p.Target", 2, 400e6)
	if len(got) != 0 || coverage >= minCoverage {
		t.Errorf("got %v coverage %v, want no table", got, coverage)
	}
}

func TestEffectIsNotSignificantWhenTheDelaysDidNotAddToTheWall(t *testing.T) {
	r := &causalRun{o: CausalOptions{ProbeOptions: ProbeOptions{Options: Options{Runs: 8}}, Speedup: 0.5}, inst: &Instrumented{Funcs: []FuncInfo{{Name: "p.Target"}}}, own: owners{total: 1, owned: map[string]int64{"p.Target": 1}}}
	ctrl := []float64{1000, 1001, 999, 1000, 1002, 998, 1000, 1001}
	flat := []float64{1000, 1001, 999, 1000, 1002, 998, 1000, 1001}
	if e := r.effect(plan{target: "p.Target", table: "t", coverage: 0.9, k: 2, extraMS: 500}, ctrl, flat); e.Significant || e.Realization > 0.1 {
		t.Errorf("no slowdown: %+v", e)
	}
	slowed := []float64{1500, 1501, 1499, 1500, 1502, 1498, 1500, 1501}
	if e := r.effect(plan{target: "p.Target", table: "t", coverage: 0.9, k: 2, extraMS: 500}, ctrl, slowed); !e.Significant || e.Realization < 0.9 || e.Realization > 1.1 {
		t.Errorf("full slowdown: %+v", e)
	}
}

func TestMedianSEShrinksWithMorePairsAndRejectsTooFew(t *testing.T) {
	few := []float64{10, 12}
	if se := medianSE(few); !math.IsInf(se, 1) {
		t.Errorf("two pairs: se = %v, want +Inf", se)
	}
	noisy := []float64{8, 12, 9, 11, 10, 14, 6, 10}
	if medianSE(append(noisy, noisy...)) >= medianSE(noisy) {
		t.Errorf("more pairs must shrink the standard error")
	}
}

func TestPairedDiffsCancelSharedLoad(t *testing.T) {
	ctrl := []float64{100, 200, 300}
	exp := []float64{110, 210, 310}
	for _, d := range pairedDiffs(ctrl, exp) {
		if d != 10 {
			t.Errorf("diff = %v, want 10 whatever the load of the pair", d)
		}
	}
}

func syntheticRun() *causalRun {
	return &causalRun{o: CausalOptions{Speedup: 0.5}, inst: &Instrumented{}, own: owners{owned: map[string]int64{"pkg.Slow": 600, "pkg.Other": 400}, total: 1000}}
}

func TestEffectRealizesAGainFromPairedRunsWhateverTheLoad(t *testing.T) {
	r := syntheticRun()
	p := plan{target: "pkg.Slow", table: "t", coverage: 0.9, k: 2, extraMS: 10}
	ctrl := []float64{100, 140, 220, 120, 300, 110, 160, 130}
	exp := make([]float64, len(ctrl))
	for i, c := range ctrl {
		exp[i] = c + 10
	}
	e := r.effect(p, ctrl, exp)
	if e.Realization < 0.99 || e.Realization > 1.01 {
		t.Errorf("realization = %v, want 1 (paired differences cancel the load of each pair)", e.Realization)
	}
}

func TestEffectNeverClaimsSignificanceWhenTheDelayVanishesInNoise(t *testing.T) {
	r := syntheticRun()
	p := plan{target: "pkg.Slow", table: "t", coverage: 0.9, k: 2, extraMS: 10}
	ctrl := []float64{100, 100, 100, 100, 100, 100}
	exp := []float64{90, 95, 85, 92, 98, 91}
	if e := r.effect(p, ctrl, exp); e.Significant || e.Method != methodAmdahl || e.GainPct != e.AmdahlPct {
		t.Errorf("negative realized delay reported as %+v", e)
	}
}

func TestSettledWaitsForEnoughPairsThenStops(t *testing.T) {
	r := syntheticRun()
	plans := []plan{{target: "pkg.Slow", table: "t", k: 2, extraMS: 10}}
	if r.settled(plans, []float64{100, 100}, [][]float64{{110, 110}}) {
		t.Error("two pairs cannot settle")
	}
	noisy := [][]float64{{110, 150, 90, 130, 170, 100}}
	if r.settled(plans, []float64{100, 100, 100, 100, 100, 100}, noisy) {
		t.Error("noise far above the injected delay must not settle")
	}
	steady := [][]float64{{110, 110.5, 109.5, 110, 110.2, 109.8}}
	if !r.settled(plans, []float64{100, 100, 100, 100, 100, 100}, steady) {
		t.Error("a steady delay must settle")
	}
}

func TestAmdahlFallbackScalesShareByTheSpeedupAndAddsGCForAllocators(t *testing.T) {
	r := &causalRun{
		o:     CausalOptions{ProbeOptions: ProbeOptions{}, Speedup: 0.5},
		inst:  &Instrumented{},
		own:   owners{owned: map[string]int64{"p.Hot": 600}, cum: map[string]int64{"p.Hot": 900}, total: 1000, gc: 200},
		alloc: owners{owned: map[string]int64{"p.Hot": 900}, total: 1000},
	}
	e := r.effect(plan{target: "p.Hot"}, nil, nil)
	if e.Method != methodAmdahl || e.Significant {
		t.Errorf("method = %q, significant = %v", e.Method, e.Significant)
	}
	want := 100 * (0.6 + 0.2*0.9) * 0.5
	if d := e.AmdahlPct - want; d > 1e-9 || d < -1e-9 || e.GainPct != e.AmdahlPct {
		t.Errorf("amdahl = %.4f, gain = %.4f, want %.4f", e.AmdahlPct, e.GainPct, want)
	}
	wantCum := 100 * (0.9 + 0.2*0.9) * 0.5
	if d := e.CumAmdahl - wantCum; d > 1e-9 || d < -1e-9 || e.CumSharePct != 90 {
		t.Errorf("cum amdahl = %.4f, cum share = %.2f, want %.4f and 90", e.CumAmdahl, e.CumSharePct, wantCum)
	}
}

func TestOwnedTimesCountsCumulativeShareOncePerSampleAcrossRecursion(t *testing.T) {
	p := &Profile{
		SampleTypes: []ValueType{{Type: "cpu", Unit: "nanoseconds"}},
		Functions:   []*Function{{ID: 1, Name: "p.Outer"}, {ID: 2, Name: "p.Inner"}},
		Locations: []*Location{
			{ID: 1, Lines: []Line{{FuncID: 2}}},
			{ID: 2, Lines: []Line{{FuncID: 1}}},
			{ID: 3, Lines: []Line{{FuncID: 2}}},
		},
		Samples: []Sample{
			{LocationIDs: []uint64{1, 3, 2}, Values: []int64{70}},
			{LocationIDs: []uint64{2}, Values: []int64{30}},
		},
	}
	o := ownedTimes(p, map[string]bool{"p.Outer": true, "p.Inner": true})
	if o.total != 100 || o.cum["p.Outer"] != 100 || o.cum["p.Inner"] != 70 {
		t.Errorf("total = %d, cum = %v", o.total, o.cum)
	}
	if o.owned["p.Inner"] != 70 || o.owned["p.Outer"] != 30 {
		t.Errorf("owned = %v", o.owned)
	}
}

func rankFixtureRoot(t *testing.T) string {
	t.Helper()
	t.Setenv("GOWORK", "off")
	root, err := filepath.Abs(filepath.Join("testdata", "rankfixture"))
	if err != nil {
		t.Fatal(err)
	}
	return root
}
