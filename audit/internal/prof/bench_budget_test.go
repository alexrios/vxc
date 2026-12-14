package prof

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func benchVerdictFor(vs []Verdict, metric string) Verdict {
	for _, v := range vs {
		if v.Metric == metric {
			return v
		}
	}
	return Verdict{}
}

func budgetOf(id string, ns, bytes, allocs []float64) *Baseline {
	return &Baseline{Version: baselineVersion, Tests: map[string]BaselineTest{}, Benchmarks: map[string]BaselineBench{id: {NsOp: ns, BytesOp: bytes, AllocsOp: allocs}}}
}

var (
	around100 = []float64{98, 99, 100, 101, 102, 98.5, 99.5, 100.5, 101.5, 100}
	around130 = []float64{128, 129, 130, 131, 132, 128.5, 129.5, 130.5, 131.5, 130}
	around103 = []float64{101, 102, 103, 104, 105, 101.5, 102.5, 103.5, 104.5, 103}
	around70  = []float64{68, 69, 70, 71, 72, 68.5, 69.5, 70.5, 71.5, 70}
)

func TestCheckBenchFlagsClearSlowdown(t *testing.T) {
	base := budgetOf("p.BenchmarkX", around100, nil, nil)
	vs := CheckBench(base, []BenchResult{{Package: "p", Name: "BenchmarkX", NsOp: around130}}, 0.05)
	v := benchVerdictFor(vs, "bench_ns_op")
	if !v.Regression || v.P >= 0.05 || v.CILoPct <= 0 {
		t.Errorf("30%% slowdown not flagged: %+v", v)
	}
}

func TestCheckBenchIgnoresNoise(t *testing.T) {
	shuffled := slices.Clone(around100)
	slices.Reverse(shuffled)
	base := budgetOf("p.BenchmarkX", around100, nil, nil)
	vs := CheckBench(base, []BenchResult{{Package: "p", Name: "BenchmarkX", NsOp: shuffled}}, 0.05)
	if Regressed(vs) {
		t.Errorf("noise flagged: %+v", vs)
	}
	if v := benchVerdictFor(vs, "bench_ns_op"); v.Improvement {
		t.Errorf("noise read as improvement: %+v", v)
	}
}

func TestCheckBenchNeedsFiveSamples(t *testing.T) {
	base := budgetOf("p.BenchmarkX", []float64{100, 100, 100, 100}, nil, nil)
	vs := CheckBench(base, []BenchResult{{Package: "p", Name: "BenchmarkX", NsOp: []float64{200, 200, 200, 200}}}, 0.05)
	v := benchVerdictFor(vs, "bench_ns_op")
	if v.Regression || v.Improvement || v.P != 1 {
		t.Errorf("4 samples flagged or tested: %+v", v)
	}
}

func TestCheckBenchSmallShiftBelowToleranceIsNotARegression(t *testing.T) {
	base := budgetOf("p.BenchmarkX", around100, nil, nil)
	vs := CheckBench(base, []BenchResult{{Package: "p", Name: "BenchmarkX", NsOp: around103}}, 0.05)
	if v := benchVerdictFor(vs, "bench_ns_op"); v.Regression {
		t.Errorf("3%% shift flagged at 5%% tolerance: %+v", v)
	}
}

func TestCheckBenchFlagsImprovement(t *testing.T) {
	base := budgetOf("p.BenchmarkX", around100, nil, nil)
	vs := CheckBench(base, []BenchResult{{Package: "p", Name: "BenchmarkX", NsOp: around70}}, 0.05)
	if v := benchVerdictFor(vs, "bench_ns_op"); !v.Improvement || v.Regression {
		t.Errorf("30%% speedup not an improvement: %+v", v)
	}
}

func TestCheckBenchAllocsDeterministic(t *testing.T) {
	ones := []float64{1, 1, 1, 1, 1}
	base := budgetOf("p.BenchmarkX", around100, []float64{1024, 1024, 1024, 1024, 1024}, ones)
	twos := []float64{2, 2, 2, 2, 2}
	vs := CheckBench(base, []BenchResult{{Package: "p", Name: "BenchmarkX", NsOp: around100, BytesOp: []float64{1030, 1030, 1030, 1030, 1030}, AllocsOp: twos}}, 0.05)
	if v := benchVerdictFor(vs, "bench_allocs_op"); !v.Regression {
		t.Errorf("allocs 1 to 2 not flagged: %+v", v)
	}
	if v := benchVerdictFor(vs, "bench_bytes_op"); v.Regression {
		t.Errorf("1024 to 1030 bytes flagged: %+v", v)
	}
	big := []float64{1100, 1100, 1100, 1100, 1100}
	vs = CheckBench(base, []BenchResult{{Package: "p", Name: "BenchmarkX", NsOp: around100, BytesOp: big, AllocsOp: ones}}, 0.05)
	if v := benchVerdictFor(vs, "bench_bytes_op"); !v.Regression {
		t.Errorf("1024 to 1100 bytes not flagged: %+v", v)
	}
}

func TestCheckBenchMissingBenchmark(t *testing.T) {
	base := budgetOf("p.BenchmarkGone", around100, nil, nil)
	vs := CheckBench(base, nil, 0.05)
	v := benchVerdictFor(vs, "bench_missing")
	if v.Metric != "bench_missing" || v.Regression || Regressed(vs) {
		t.Errorf("missing benchmark: %+v", vs)
	}
}

func TestCheckBenchNewBenchmarkHasNoVerdict(t *testing.T) {
	base := &Baseline{Version: baselineVersion, Tests: map[string]BaselineTest{}, Benchmarks: map[string]BaselineBench{}}
	if vs := CheckBench(base, []BenchResult{{Package: "p", Name: "BenchmarkNew", NsOp: around100}}, 0.05); len(vs) != 0 {
		t.Errorf("new benchmark has verdicts: %+v", vs)
	}
}

func TestNewBenchBaselineKeepsTests(t *testing.T) {
	base := &Baseline{Version: baselineVersion, Tests: map[string]BaselineTest{"p.TestA": {WallMS: []float64{1}, AllocBytes: 5}}}
	out := NewBenchBaseline(base, []BenchResult{{Package: "p", Name: "BenchmarkX", NsOp: around100}})
	if got := out.Tests["p.TestA"]; got.AllocBytes != 5 || len(got.WallMS) != 1 {
		t.Errorf("tests changed: %+v", out.Tests)
	}
	if _, ok := out.Benchmarks["p.BenchmarkX"]; !ok {
		t.Errorf("benchmark not recorded: %+v", out.Benchmarks)
	}
	fresh := NewBenchBaseline(nil, nil)
	if fresh.Version != baselineVersion || fresh.Tests == nil {
		t.Errorf("nil base: %+v", fresh)
	}
}

func TestRatchetBenchNeverWorsens(t *testing.T) {
	base := budgetOf("p.BenchmarkX", around100, []float64{1024, 1024, 1024, 1024, 1024}, []float64{1, 1, 1, 1, 1})
	rs := []BenchResult{
		{Package: "p", Name: "BenchmarkX", NsOp: around70, BytesOp: []float64{1024, 1024, 1024, 1024, 1024}, AllocsOp: []float64{2, 2, 2, 2, 2}},
		{Package: "p", Name: "BenchmarkNew", NsOp: around100},
	}
	out := RatchetBench(base, rs, CheckBench(base, rs, 0.05))
	x := out.Benchmarks["p.BenchmarkX"]
	if !slices.Equal(x.NsOp, around70) {
		t.Errorf("improved ns not taken: %+v", x.NsOp)
	}
	if !slices.Equal(x.AllocsOp, []float64{1, 1, 1, 1, 1}) {
		t.Errorf("worse allocs replaced: %v", x.AllocsOp)
	}
	if _, ok := out.Benchmarks["p.BenchmarkNew"]; !ok {
		t.Errorf("new benchmark not added")
	}
}

func TestKeepBenchmarksSurvivesATestsUpdate(t *testing.T) {
	old := budgetOf("p.BenchmarkX", []float64{1, 2, 3, 4, 5}, nil, nil)
	next := KeepBenchmarks(NewBaseline(&Result{}), old)
	if len(next.Benchmarks["p.BenchmarkX"].NsOp) != 5 {
		t.Fatalf("benchmarks dropped: %+v", next.Benchmarks)
	}
	if got := KeepBenchmarks(NewBaseline(&Result{}), nil); len(got.Benchmarks) != 0 {
		t.Fatalf("nil old produced %+v", got.Benchmarks)
	}
}

func TestRatchetKeepsBenchmarks(t *testing.T) {
	old := budgetOf("p.BenchmarkX", []float64{1, 2, 3, 4, 5}, nil, nil)
	out := Ratchet(old, &Result{}, nil)
	if len(out.Benchmarks["p.BenchmarkX"].NsOp) != 5 {
		t.Fatalf("benchmarks dropped by the ratchet: %+v", out.Benchmarks)
	}
}

func roundPairs(rng *rand.Rand, id string, n int, spread, drift, shift float64) BenchPair {
	p := BenchPair{ID: id}
	for range n {
		m := 100 * (1 + drift)
		p.BaseNs = append(p.BaseNs, m*(1+spread*rng.NormFloat64()))
		p.HeadNs = append(p.HeadNs, m*(1+shift)*(1+spread*rng.NormFloat64()))
		p.BaseAllocs = append(p.BaseAllocs, 1)
		p.HeadAllocs = append(p.HeadAllocs, 1)
		p.BaseBytes = append(p.BaseBytes, 1024)
		p.HeadBytes = append(p.HeadBytes, 1024)
	}
	return p
}

func pairVerdict(vs []Verdict, id string) Verdict {
	for _, v := range vs {
		if v.Test == id && v.Metric == "bench_ns_op" {
			return v
		}
	}
	return Verdict{}
}

func TestPairedRunWideDriftGivesNoFlags(t *testing.T) {
	flagged := 0
	for seed := range uint64(200) {
		rng := rand.New(rand.NewPCG(seed, 1))
		var ps []BenchPair
		for i := range 10 {
			ps = append(ps, roundPairs(rng, fleetID(i), 20, 0.058, 0.08, 0))
		}
		if Regressed(CheckBenchPaired(ps, 0.05, 0.05)) {
			flagged++
		}
	}
	if flagged > 4 {
		t.Fatalf("paired +8%% drift flagged in %d of 200 runs, want about 1%% at familywise 0.01", flagged)
	}
}

func TestPairedSlowdownAmidDriftIsFlagged(t *testing.T) {
	for seed := range uint64(5) {
		rng := rand.New(rand.NewPCG(seed, 2))
		var ps []BenchPair
		for i := range 10 {
			shift := 0.0
			if i == 3 {
				shift = 0.25
			}
			ps = append(ps, roundPairs(rng, fleetID(i), 20, 0.058, 0.08, shift))
		}
		vs := CheckBenchPaired(ps, 0.05, 0.05)
		if v := pairVerdict(vs, fleetID(3)); !v.Regression {
			t.Fatalf("seed %d: 25%% slowdown not flagged: %+v", seed, v)
		}
		for i := range 10 {
			if i != 3 && pairVerdict(vs, fleetID(i)).Regression {
				t.Fatalf("seed %d: unchanged benchmark %d flagged", seed, i)
			}
		}
	}
}

func TestPairedEchoSpreadWithoutChangeGivesNoFlags(t *testing.T) {
	flagged := 0
	for seed := range uint64(200) {
		rng := rand.New(rand.NewPCG(seed, 3))
		ps := []BenchPair{roundPairs(rng, fleetID(0), 20, 0.058, 0, 0)}
		if Regressed(CheckBenchPaired(ps, 0.05, 0.05)) {
			flagged++
		}
	}
	if flagged > 4 {
		t.Fatalf("echo-like spread flagged in %d of 200 runs, want about 1%%", flagged)
	}
}

func TestPairedAllocsStayExact(t *testing.T) {
	p := BenchPair{ID: fleetID(0), BaseNs: []float64{100, 100, 100, 100, 100}, HeadNs: []float64{100, 100, 100, 100, 100}, BaseAllocs: []float64{1, 1, 1, 1, 1}, HeadAllocs: []float64{2, 2, 2, 2, 2}}
	if v := benchVerdictFor(CheckBenchPaired([]BenchPair{p}, 0.05, 0.05), "bench_allocs_op"); !v.Regression {
		t.Fatalf("allocs 1 to 2 not flagged: %+v", v)
	}
}

func TestStoredShiftInsideSpreadIsInconclusive(t *testing.T) {
	base := budgetOf("p.BenchmarkX", around100, nil, nil)
	head := []BenchResult{{Package: "p", Name: "BenchmarkX", NsOp: around103}}
	vs := checkStored(base, head, 0.05, 0.05, func(string) float64 { return 0.096 })
	_ = vs
	shifted := make([]float64, len(around100))
	for i, x := range around100 {
		shifted[i] = x * 1.08
	}
	vs = checkStored(base, []BenchResult{{Package: "p", Name: "BenchmarkX", NsOp: shifted}}, 0.05, 0.05, func(string) float64 { return 0.096 })
	if Regressed(vs) {
		t.Fatalf("8%% shift inside 9.6%% spread flagged: %+v", vs)
	}
	if benchVerdictFor(vs, "bench_ns_op_inconclusive").Metric == "" {
		t.Fatalf("8%% shift inside spread not inconclusive: %+v", vs)
	}
	if vs := checkStored(base, []BenchResult{{Package: "p", Name: "BenchmarkX", NsOp: around130}}, 0.05, 0.05, func(string) float64 { return 0.096 }); !Regressed(vs) {
		t.Fatalf("30%% shift above spread not flagged: %+v", vs)
	}
}

func TestWilcoxonPExactSmallSample(t *testing.T) {
	d := []float64{1, 2, 3, 4, 5}
	if up, low := wilcoxonP(d); up != 0.03125 || low != 1 {
		t.Fatalf("one-sided p for 5 positive pairs = %v, %v, want 0.03125, 1", up, low)
	}
}

func fleetID(i int) string { return "p.Benchmark" + string(rune('A'+i)) }

func TestMinPairsGuardsTooFewRounds(t *testing.T) {
	need := MinPairs(50, pairedAlpha)
	if need != 20 || MinPairs(100000, pairedAlpha) < 20 {
		t.Fatalf("MinPairs(50) = %d, want 20", need)
	}
	rng := rand.New(rand.NewPCG(1, 4))
	ps := []BenchPair{roundPairs(rng, "p.A", 10, 0.01, 0, 0.5)}
	for i := range 49 {
		ps = append(ps, roundPairs(rng, fleetID(i%26)+string(rune('a'+i/26)), need, 0.01, 0, 0))
	}
	vs := CheckBenchPaired(ps, 0.05, 0.05)
	var got Verdict
	for _, v := range vs {
		if v.Test == "p.A" && v.Metric == "bench_too_few_pairs" {
			got = v
		}
	}
	if !got.Regression || got.Base != float64(need) || got.Now != 10 {
		t.Fatalf("10 rounds not failed with required n %d: %+v", need, got)
	}
	if v := pairVerdict(vs, "p.A"); v.Metric != "" {
		t.Fatalf("too-few benchmark still got a time verdict: %+v", v)
	}
}

func TestEstimatorsAgreeRejectsAShiftTheMediansDoNotShow(t *testing.T) {
	p := BenchPair{ID: fleetID(0)}
	for range 20 {
		p.BaseNs = append(p.BaseNs, 100)
		p.HeadNs = append(p.HeadNs, 90)
	}
	if !estimatorsAgree(p, math.Log(0.9), 0.05) {
		t.Error("medians and shift at -10% must agree")
	}
	if estimatorsAgree(p, math.Log(0.8), 0.05) {
		t.Error("a -20% shift over -10% medians must be vetoed")
	}
}

func TestPairedImprovementReportsThePOfItsOwnDirection(t *testing.T) {
	rng := rand.New(rand.NewPCG(7, 7))
	p := roundPairs(rng, fleetID(0), 20, 0.01, 0, -0.2)
	v := pairVerdict(CheckBenchPaired([]BenchPair{p}, 0.05, 0.05), fleetID(0))
	if !v.Improvement {
		t.Fatalf("-20%% not flagged: %+v", v)
	}
	if v.P > pairedAlpha {
		t.Errorf("improved p = %v, want the p of the faster tail below %v", v.P, pairedAlpha)
	}
}

func TestAggregateShiftIgnoresOneNoisyBenchmark(t *testing.T) {
	var vs []Verdict
	for range 30 {
		vs = append(vs, Verdict{Metric: "bench_ns_op", DeltaPct: -2})
	}
	vs = append(vs, Verdict{Metric: "bench_ns_op", DeltaPct: 50, Regression: true})
	g, p, n := AggregateShift(vs)
	if n != 31 || g >= 0 || p < 0.5 {
		t.Errorf("one +50%% among thirty -2%%: geomean %.2f%% p(slower) %.3f n %d, want a net gain and a high p", g, p, n)
	}
}

func TestAggregateShiftSeesASlowerRun(t *testing.T) {
	var vs []Verdict
	for i := range 20 {
		vs = append(vs, Verdict{Metric: "bench_ns_op", DeltaPct: 3 + float64(i%3)})
	}
	g, p, _ := AggregateShift(vs)
	if g <= 0 || p > 0.01 {
		t.Errorf("twenty slower benchmarks: geomean %.2f%% p(slower) %.3f, want slower and significant", g, p)
	}
}

func blockPair(shiftA, shiftB float64) BenchPair {
	p := BenchPair{ID: fleetID(0), Block: 10}
	for blk, shift := range []float64{shiftA, shiftB} {
		for i := range 10 {
			jitter := 1 + 0.004*float64(i%5-2)
			p.BaseNs = append(p.BaseNs, 100*jitter)
			p.HeadNs = append(p.HeadNs, 100*(1+shift)*jitter*(1+0.001*float64(blk)))
			p.BaseAllocs = append(p.BaseAllocs, 1)
			p.HeadAllocs = append(p.HeadAllocs, 1)
			p.BaseBytes = append(p.BaseBytes, 1024)
			p.HeadBytes = append(p.HeadBytes, 1024)
		}
	}
	return p
}

func TestPairedShiftInOneProcessOnlyIsNotFlagged(t *testing.T) {
	unblocked := blockPair(0, 0.3)
	unblocked.Block = 0
	if v := pairVerdict(CheckBenchPaired([]BenchPair{unblocked}, 0.05, 0.05), fleetID(0)); !v.Regression {
		t.Fatalf("without the block size the shift is flagged: %+v", v)
	}
	v := pairVerdict(CheckBenchPaired([]BenchPair{blockPair(0, 0.3)}, 0.05, 0.05), fleetID(0))
	if v.Regression || v.Improvement {
		t.Fatalf("a +30%% shift in one of two processes was flagged: %+v", v)
	}
}

func TestPairedShiftInEveryProcessIsFlagged(t *testing.T) {
	if v := pairVerdict(CheckBenchPaired([]BenchPair{blockPair(0.3, 0.3)}, 0.05, 0.05), fleetID(0)); !v.Regression {
		t.Fatalf("a +30%% shift in both processes was not flagged: %+v", v)
	}
	if v := pairVerdict(CheckBenchPaired([]BenchPair{blockPair(-0.2, -0.2)}, 0.05, 0.05), fleetID(0)); !v.Improvement {
		t.Fatalf("a -20%% shift in both processes was not flagged: %+v", v)
	}
}

func TestBlocksAgreeWithoutBlockSizeKeepsTheOldRule(t *testing.T) {
	p := blockPair(0, 0.3)
	p.Block = 0
	if !blocksAgree(p, math.Log(1.15), 0.05) {
		t.Error("a pair with no block size must not be vetoed")
	}
}
