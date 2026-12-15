package prof

import (
	"cmp"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/versatile-sh/vxc/audit/internal/stats"
)

const (
	benchMinSamples  = 5
	benchConfidence  = 0.95
	benchBytesFloor  = 16
	benchAllocsFloor = 1
)

type benchMetric struct {
	id, metric string
}

// BenchID is the package-qualified benchmark name.
func BenchID(r BenchResult) string { return r.Package + "." + r.Name }

// NewBenchBaseline returns base with the samples of rs recorded in its benchmarks; Tests is kept, a nil base starts a new budget.
func NewBenchBaseline(base *Baseline, rs []BenchResult) *Baseline {
	out := cloneBaseline(base)
	for _, r := range rs {
		out.Benchmarks[BenchID(r)] = benchOf(r)
	}
	return out
}

// CheckBench is CheckBenchTol with one tolerance for the time and the allocation metrics.
func CheckBench(base *Baseline, rs []BenchResult, tol float64) []Verdict {
	return CheckBenchTol(base, rs, tol, tol)
}

// CheckBenchTol compares the budget with rs taken in another run: bytes and allocations exactly, time with a Mann-Whitney test; a shift inside the spread is inconclusive.
// Machine drift between runs is not removed here, so use CheckBenchPaired for a decisive time verdict.
func CheckBenchTol(base *Baseline, rs []BenchResult, tolNs, tolAlloc float64) []Verdict {
	return checkStored(base, rs, tolNs, tolAlloc, noSpread)
}

func noSpread(string) float64 { return 0 }

func checkStored(base *Baseline, rs []BenchResult, tolNs, tolAlloc float64, spreadOf func(id string) float64) []Verdict {
	now := map[string]BenchResult{}
	for _, r := range rs {
		now[BenchID(r)] = r
	}
	var out []Verdict
	for _, id := range slices.Sorted(maps.Keys(base.Benchmarks)) {
		b := base.Benchmarks[id]
		r, ok := now[id]
		if !ok {
			out = append(out, Verdict{Test: id, Metric: "bench_missing", P: 1})
			continue
		}
		out = append(out,
			nsVerdict(id, b.NsOp, r.NsOp, tolNs, spreadOf(id)),
			exactVerdict(id, "bench_bytes_op", b.BytesOp, r.BytesOp, tolAlloc, benchBytesFloor),
			exactVerdict(id, "bench_allocs_op", b.AllocsOp, r.AllocsOp, tolAlloc, benchAllocsFloor),
		)
	}
	return out
}

// BenchPair holds one interleaved base and head run: element i of BaseNs and HeadNs comes from round i, run back to back on the same machine state.
type BenchPair struct {
	ID                     string
	Block                  int
	BaseNs, HeadNs         []float64
	BaseAllocs, HeadAllocs []float64
	BaseBytes, HeadBytes   []float64
}

// CheckBenchPaired compares head with base per round and flags a time regression only when the Hodges-Lehmann shift exceeds tolNs and the shift is significantly above zero under Holm at familywise alpha 0.01 across the run.
// A benchmark with fewer pairs than MinPairs fails with bench_too_few_pairs instead of passing silently. Allocations and bytes are exact.
func CheckBenchPaired(pairs []BenchPair, tolNs, tolAlloc float64) []Verdict {
	ps := slices.Clone(pairs)
	slices.SortFunc(ps, func(a, b BenchPair) int { return strings.Compare(a.ID, b.ID) })
	need := MinPairs(len(ps), pairedAlpha)
	st := make([]pairedNs, len(ps))
	up := make([]float64, len(ps))
	down := make([]float64, len(ps))
	for i, p := range ps {
		st[i] = pairedNsStat(p.ID, p.BaseNs, p.HeadNs)
		if n := pairCount(p); n < need {
			st[i].ok = false
		}
		up[i], down[i] = st[i].pUp, st[i].pDown
	}
	rejUp := holm(up, pairedAlpha, st)
	rejDown := holm(down, pairedAlpha, st)
	var out []Verdict
	for i, p := range ps {
		v := st[i].v
		if n := pairCount(p); n < need {
			v = Verdict{Test: p.ID, Metric: "bench_too_few_pairs", Base: float64(need), Now: float64(n), P: 1, Regression: true}
		} else {
			agree := estimatorsAgree(p, st[i].est, tolNs) && blocksAgree(p, st[i].est, tolNs)
			v.Regression = rejUp[i] && st[i].est > math.Log1p(tolNs) && agree
			v.Improvement = rejDown[i] && st[i].est < math.Log1p(-tolNs) && agree
			if v.Improvement {
				v.P = st[i].pDown
			}
		}
		out = append(out,
			v,
			exactVerdict(p.ID, "bench_bytes_op", p.BaseBytes, p.HeadBytes, tolAlloc, benchBytesFloor),
			exactVerdict(p.ID, "bench_allocs_op", p.BaseAllocs, p.HeadAllocs, tolAlloc, benchAllocsFloor),
		)
	}
	return out
}

// AggregateShift summarises the time verdicts of one paired run as the geometric mean shift in percent and the signed-rank p that the benchmarks are slower overall; one noisy benchmark cannot move it.
func AggregateShift(vs []Verdict) (geomeanPct, pSlower float64, n int) {
	var d []float64
	for _, v := range vs {
		if v.Metric == "bench_ns_op" && v.DeltaPct > -100 {
			d = append(d, math.Log1p(v.DeltaPct/100))
		}
	}
	if len(d) == 0 {
		return 0, 1, 0
	}
	sum := 0.0
	for _, x := range d {
		sum += x
	}
	up, _ := wilcoxonP(d)
	return 100 * math.Expm1(sum/float64(len(d))), up, len(d)
}

// MinPairs is the fewest rounds per benchmark for nBench benchmarks at familywise alpha: the smallest exact signed-rank p must clear the first Holm step.
// The floor of 20 rounds gives 0.75 detection of +10% on echo-like noise with 50 benchmarks.
func MinPairs(nBench int, alpha float64) int {
	exact := int(math.Ceil(math.Log2(float64(max(nBench, 1)) / alpha)))
	return max(exact, minPairsPower)
}

const minPairsPower = 20

func pairCount(p BenchPair) int {
	return min(len(p.BaseNs), len(p.HeadNs))
}

const pairedAlpha = 0.01

func estimatorsAgree(p BenchPair, est, tol float64) bool {
	n := pairCount(p)
	base, head := stats.Median(p.BaseNs[:n]), stats.Median(p.HeadNs[:n])
	if base <= 0 || head <= 0 {
		return false
	}
	return math.Abs(est-math.Log(head/base)) <= math.Log1p(tol)
}

func blocksAgree(p BenchPair, est, tol float64) bool {
	n := pairCount(p)
	if p.Block <= 0 || n < 2*p.Block {
		return true
	}
	floor := math.Log1p(tol) / 2
	for lo := 0; lo+p.Block <= n; lo += p.Block {
		d := make([]float64, 0, p.Block)
		for i := lo; i < lo+p.Block; i++ {
			if p.BaseNs[i] > 0 && p.HeadNs[i] > 0 {
				d = append(d, math.Log(p.HeadNs[i]/p.BaseNs[i]))
			}
		}
		if len(d) == 0 {
			return false
		}
		m := stats.Median(d)
		if m*est <= 0 || math.Abs(m) < floor {
			return false
		}
	}
	return true
}

type pairedNs struct {
	v          Verdict
	est        float64
	pUp, pDown float64
	ok         bool
}

func pairedNsStat(id string, base, head []float64) pairedNs {
	n := min(len(base), len(head))
	v := Verdict{Test: id, Metric: "bench_ns_op", Base: stats.Median(base[:n]), Now: stats.Median(head[:n]), P: 1}
	v.DeltaPct = pct(v.Base, v.Now)
	st := pairedNs{v: v, pUp: 1, pDown: 1}
	d := make([]float64, 0, n)
	for i := range n {
		if base[i] > 0 && head[i] > 0 {
			d = append(d, math.Log(head[i]/base[i]))
		}
	}
	if len(d) < benchMinSamples {
		return st
	}
	est, lo, hi := hodgesLehmann(d, benchConfidence)
	st.est, st.ok = est, true
	st.pUp, st.pDown = wilcoxonP(d)
	st.v.P = st.pUp
	st.v.DeltaPct = 100 * (math.Exp(est) - 1)
	st.v.CILoPct, st.v.CIHiPct = 100*(math.Exp(lo)-1), 100*(math.Exp(hi)-1)
	return st
}

func holm(ps []float64, alpha float64, st []pairedNs) []bool {
	rej := make([]bool, len(ps))
	var idx []int
	for i := range ps {
		if st[i].ok {
			idx = append(idx, i)
		}
	}
	slices.SortFunc(idx, func(a, b int) int { return cmp.Compare(ps[a], ps[b]) })
	m := len(idx)
	for k, i := range idx {
		if ps[i] > alpha/float64(m-k) {
			break
		}
		rej[i] = true
	}
	return rej
}

func hodgesLehmann(d []float64, conf float64) (est, lo, hi float64) {
	n := float64(len(d))
	w := make([]float64, 0, len(d)*(len(d)+1)/2)
	for i := range d {
		for j := i; j < len(d); j++ {
			w = append(w, (d[i]+d[j])/2)
		}
	}
	slices.Sort(w)
	z := math.Sqrt2 * math.Erfinv(conf)
	k := max(0, int(math.Round(n*(n+1)/4-z*math.Sqrt(n*(n+1)*(2*n+1)/24))))
	return stats.MedianSorted(w), w[k], w[len(w)-1-k]
}

func wilcoxonP(d []float64) (upper, lower float64) {
	var nz []float64
	for _, x := range d {
		if x != 0 {
			nz = append(nz, x)
		}
	}
	n := len(nz)
	if n == 0 {
		return 1, 1
	}
	idx := make([]int, n)
	for i := range idx {
		idx[i] = i
	}
	slices.SortFunc(idx, func(a, b int) int { return cmp.Compare(math.Abs(nz[a]), math.Abs(nz[b])) })
	rank2 := make([]int, n)
	for i := 0; i < n; {
		j := i
		for j < n && math.Abs(nz[idx[j]]) == math.Abs(nz[idx[i]]) {
			j++
		}
		for k := i; k < j; k++ {
			rank2[idx[k]] = i + j + 1
		}
		i = j
	}
	total := n * (n + 1)
	obs := 0
	for i := range n {
		if nz[i] > 0 {
			obs += rank2[i]
		}
	}
	cnt := make([]float64, total+1)
	cnt[0] = 1
	reach := 0
	for _, r := range rank2 {
		reach += r
		for s := reach; s >= r; s-- {
			cnt[s] += cnt[s-r]
		}
	}
	var up, low float64
	for s := range cnt {
		if s >= obs {
			up += cnt[s]
		}
		if s <= obs {
			low += cnt[s]
		}
	}
	norm := math.Pow(2, float64(n))
	return math.Min(1, up/norm), math.Min(1, low/norm)
}

func nsVerdict(id string, base, now []float64, tol, spread float64) Verdict {
	v := Verdict{Test: id, Metric: "bench_ns_op", Base: stats.Median(base), Now: stats.Median(now), P: 1}
	v.DeltaPct = pct(v.Base, v.Now)
	if len(base) < benchMinSamples || len(now) < benchMinSamples {
		return v
	}
	v.P = stats.MannWhitneyP(base, now)
	lo, hi := stats.MedianDeltaCI(base, now, benchConfidence)
	v.CILoPct, v.CIHiPct = 100*lo, 100*hi
	if v.P < significance && v.Now > v.Base*(1+tol) && lo > 0 {
		if v.DeltaPct/100 <= spread {
			v.Metric = "bench_ns_op_inconclusive"
		} else {
			v.Regression = true
		}
	}
	v.Improvement = v.P < significance && v.Now < v.Base*(1-tol) && hi < 0
	return v
}

func exactVerdict(id, metric string, base, now []float64, tol, floor float64) Verdict {
	v := Verdict{Test: id, Metric: metric, Base: stats.Median(base), Now: stats.Median(now), P: 1}
	v.DeltaPct = pct(v.Base, v.Now)
	if len(base) == 0 || len(now) == 0 {
		return v
	}
	v.Regression = v.Now > v.Base*(1+tol) && v.Now-v.Base >= floor
	v.Improvement = v.Now < v.Base*(1-tol) && v.Base-v.Now >= floor
	return v
}

// RatchetBench returns the budget tightened by rs: new benchmarks are added and a metric with a significant improvement takes its new samples.
func RatchetBench(base *Baseline, rs []BenchResult, vs []Verdict) *Baseline {
	out := cloneBaseline(base)
	better := map[benchMetric]bool{}
	for _, v := range vs {
		if v.Improvement {
			better[benchMetric{v.Test, v.Metric}] = true
		}
	}
	for _, r := range rs {
		id := BenchID(r)
		old, ok := out.Benchmarks[id]
		if !ok {
			out.Benchmarks[id] = benchOf(r)
			continue
		}
		if better[benchMetric{id, "bench_ns_op"}] {
			old.NsOp = slices.Clone(r.NsOp)
		}
		if better[benchMetric{id, "bench_bytes_op"}] {
			old.BytesOp = slices.Clone(r.BytesOp)
		}
		if better[benchMetric{id, "bench_allocs_op"}] {
			old.AllocsOp = slices.Clone(r.AllocsOp)
		}
		out.Benchmarks[id] = old
	}
	return out
}

func benchOf(r BenchResult) BaselineBench {
	return BaselineBench{NsOp: slices.Clone(r.NsOp), BytesOp: slices.Clone(r.BytesOp), AllocsOp: slices.Clone(r.AllocsOp)}
}

func cloneBaseline(base *Baseline) *Baseline {
	if base == nil {
		return &Baseline{Version: baselineVersion, Tests: map[string]BaselineTest{}, Benchmarks: map[string]BaselineBench{}}
	}
	out := &Baseline{Version: base.Version, Tests: maps.Clone(base.Tests), Benchmarks: maps.Clone(base.Benchmarks)}
	if out.Tests == nil {
		out.Tests = map[string]BaselineTest{}
	}
	if out.Benchmarks == nil {
		out.Benchmarks = map[string]BaselineBench{}
	}
	return out
}
