package prof

import (
	"math"
	"testing"
)

func TestParseExpectationReadsSpeedupAndRemovedAllocation(t *testing.T) {
	x, err := ParseExpectation(`\.Parse$=0.15:0.3`)
	if err != nil || x.Pattern != `\.Parse$` || x.Speedup != 0.15 || x.Removed != 0.3 {
		t.Errorf("got %+v, %v", x, err)
	}
	if x, err = ParseExpectation(`\.Parse$=0.2`); err != nil || x.Removed != 0 {
		t.Errorf("speedup only: %+v, %v", x, err)
	}
	for _, bad := range []string{"", "=0.2", `x=`, `x=1.5`, `x=0.2:-1`, `(=0.2`, `x=a`} {
		if _, err := ParseExpectation(bad); err == nil {
			t.Errorf("%q must be refused", bad)
		}
	}
}

func runWith(total, gc, cum, alloc, allocTotal int64) runStat {
	return runStat{
		own:   owners{owned: map[string]int64{"p.Hot": cum}, cum: map[string]int64{"p.Hot": cum}, total: total, gc: gc},
		alloc: owners{owned: map[string]int64{"p.Hot": alloc}, total: allocTotal},
	}
}

func expectRun(runs []runStat, x Expectation) (Effect, []string) {
	r := &causalRun{o: CausalOptions{Speedup: 0.5, Expect: []Expectation{x}}, inst: &Instrumented{}, runs: runs}
	effects := []Effect{{Func: "p.Hot", CumSharePct: 50}, {Func: "p.Cold", CumSharePct: 5}}
	un := r.applyExpectations(effects)
	return effects[0], un
}

func TestExpectationPredictsCumulativeCPUPlusGCTimesRemovedAllocationAsAMedian(t *testing.T) {
	runs := []runStat{runWith(1000, 100, 500, 90, 100), runWith(1000, 120, 520, 90, 100), runWith(1000, 110, 510, 90, 100)}
	e, un := expectRun(runs, Expectation{Pattern: `\.Hot$`, Speedup: 0.2, Removed: 0.5})
	want := 100 * (0.51*0.2 + 0.11*0.5)
	if e.Method != methodExpect || math.Abs(e.GainPct-want) > 1e-9 || len(un) != 0 {
		t.Errorf("method %q gain %.4f want %.4f unmatched %v", e.Method, e.GainPct, want, un)
	}
	if e.Unstable || e.SpreadPct <= 0 {
		t.Errorf("a tight spread must be reported and trusted: %+v", e)
	}
}

func TestExpectationIsUnstableWhenTheSpreadExceedsTheGain(t *testing.T) {
	runs := []runStat{runWith(1000, 0, 10, 0, 100), runWith(1000, 0, 900, 0, 100), runWith(1000, 0, 20, 0, 100)}
	e, _ := expectRun(runs, Expectation{Pattern: `\.Hot$`, Speedup: 0.05})
	if !e.Unstable {
		t.Errorf("spread %.2f vs gain %.2f must be unstable", e.SpreadPct, e.GainPct)
	}
}

func TestExpectationNamesWhatMatchedNothing(t *testing.T) {
	_, un := expectRun([]runStat{runWith(1000, 0, 500, 0, 100)}, Expectation{Pattern: `\.Missing$`, Speedup: 0.1})
	if len(un) != 1 || un[0] != `\.Missing$` {
		t.Errorf("unmatched = %v", un)
	}
}

func TestEffectTakesTheMedianShareAcrossProfileRunsAndRanksUnstableLast(t *testing.T) {
	runs := []runStat{runWith(1000, 0, 100, 0, 100), runWith(1000, 0, 500, 0, 100), runWith(1000, 0, 120, 0, 100)}
	r := &causalRun{o: CausalOptions{Speedup: 0.5}, inst: &Instrumented{}, runs: runs}
	e := r.effect(plan{target: "p.Hot"}, nil, nil)
	if math.Abs(e.CumSharePct-12) > 1e-9 || math.Abs(e.CumAmdahl-6) > 1e-9 {
		t.Errorf("median cum share %.2f amdahl %.2f, want 12 and 6", e.CumSharePct, e.CumAmdahl)
	}
	if !e.Unstable {
		t.Errorf("spread %.2f exceeds the gain %.2f", e.SpreadPct, e.CumAmdahl)
	}
	es := []Effect{{Func: "a", Unstable: true, GainPct: 90}, {Func: "b", GainPct: 1}}
	rankEffects(es)
	if es[0].Func != "b" {
		t.Errorf("an unstable effect must not outrank a stable one: %v", es)
	}
}

func TestPooledAveragesTheRunsSoTotalsStayPerRun(t *testing.T) {
	own, alloc := pooled([]runStat{runWith(1000, 100, 500, 90, 100), runWith(3000, 300, 1500, 90, 100)})
	if own.total != 2000 || own.gc != 200 || own.owned["p.Hot"] != 1000 || own.cum["p.Hot"] != 1000 || alloc.total != 100 {
		t.Errorf("own %+v alloc %+v", own, alloc)
	}
}

func TestNeedsMoreProfilesWhenTheSpreadPassesAThirdOfTheGain(t *testing.T) {
	steady := &causalRun{o: CausalOptions{Targets: 1, Speedup: 0.5}, runs: []runStat{runWith(1000, 0, 500, 0, 100), runWith(1000, 0, 510, 0, 100), runWith(1000, 0, 490, 0, 100)}}
	if steady.needsMoreProfiles() {
		t.Error("a 2% spread must not ask for more runs")
	}
	wild := &causalRun{o: CausalOptions{Targets: 1, Speedup: 0.5}, runs: []runStat{runWith(1000, 0, 200, 0, 100), runWith(1000, 0, 700, 0, 100), runWith(1000, 0, 400, 0, 100)}}
	if !wild.needsMoreProfiles() {
		t.Error("a spread of 250 on 400 must ask for more runs")
	}
}
