package stats

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func refMannWhitney(a, b []float64, greater bool) float64 {
	n, m := len(a), len(b)
	if n == 0 || m == 0 {
		return 1
	}
	ranks := refMidranks(append(slices.Clone(a), b...))
	var obs float64
	for _, r := range ranks[:n] {
		obs += r
	}
	mean := float64(n) * float64(n+m+1) / 2
	if binomial(n+m, n) <= exactLimit {
		return refExactP(ranks, n, obs, mean, greater)
	}
	return refNormalP(ranks, n, m, obs, mean, greater)
}

func refMidranks(pooled []float64) []float64 {
	idx := make([]int, len(pooled))
	for i := range idx {
		idx[i] = i
	}
	slices.SortFunc(idx, func(a, b int) int {
		switch {
		case pooled[a] < pooled[b]:
			return -1
		case pooled[a] > pooled[b]:
			return 1
		}
		return 0
	})
	ranks := make([]float64, len(pooled))
	for i := 0; i < len(idx); {
		j := i
		for j < len(idx) && pooled[idx[j]] == pooled[idx[i]] {
			j++
		}
		mid := float64(i+j+1) / 2
		for k := i; k < j; k++ {
			ranks[idx[k]] = mid
		}
		i = j
	}
	return ranks
}

func refExactP(ranks []float64, n int, obs, mean float64, greater bool) float64 {
	var hit, all float64
	var walk func(start, left int, sum float64)
	walk = func(start, left int, sum float64) {
		if left == 0 {
			all++
			if greater && sum >= obs-1e-9 || !greater && math.Abs(sum-mean) >= math.Abs(obs-mean)-1e-9 {
				hit++
			}
			return
		}
		for i := start; i <= len(ranks)-left; i++ {
			walk(i+1, left-1, sum+ranks[i])
		}
	}
	walk(0, n, 0)
	return hit / all
}

func refNormalP(ranks []float64, n, m int, obs, mean float64, greater bool) float64 {
	total := float64(n + m)
	counts := map[float64]float64{}
	for _, r := range ranks {
		counts[r]++
	}
	var ties float64
	for _, c := range counts {
		ties += c*c*c - c
	}
	variance := float64(n) * float64(m) / 12 * (total + 1 - ties/(total*(total-1)))
	if variance <= 0 {
		return 1
	}
	sd := math.Sqrt(variance)
	if greater {
		return 0.5 * math.Erfc((obs-mean-0.5)/sd/math.Sqrt2)
	}
	return math.Erfc(max((math.Abs(obs-mean)-0.5)/sd, 0) / math.Sqrt2)
}

func refMedianDelta(before, after []float64) float64 {
	base := Median(before)
	if base == 0 {
		return 0
	}
	return (Median(after) - base) / base
}

func refMedianDeltaCI(before, after []float64, conf float64) (lo, hi float64) {
	if len(before) == 0 || len(after) == 0 {
		return 0, 0
	}
	rng := rand.New(rand.NewPCG(bootstrapSeed, bootstrapSeed))
	deltas := make([]float64, bootstrapRounds)
	x, y := make([]float64, len(before)), make([]float64, len(after))
	for i := range deltas {
		refResample(rng, x, before)
		refResample(rng, y, after)
		deltas[i] = refMedianDelta(x, y)
	}
	slices.Sort(deltas)
	tail := (1 - conf) / 2
	return deltas[int(tail*float64(bootstrapRounds-1))], deltas[int(math.Ceil((1-tail)*float64(bootstrapRounds-1)))]
}

func refResample(rng *rand.Rand, dst, src []float64) {
	for i := range dst {
		dst[i] = src[rng.IntN(len(src))]
	}
}

func sampleOf(rng *rand.Rand, kind, n int) []float64 {
	xs := make([]float64, n)
	for i := range xs {
		switch kind {
		case 0:
			xs[i] = 100 + rng.NormFloat64()
		case 1:
			xs[i] = float64(rng.IntN(6))
		case 2:
			xs[i] = 7
			if rng.IntN(5) == 0 {
				xs[i] = 8
			}
		case 3:
			xs[i] = float64(rng.IntN(3)-1) * math.Copysign(1, rng.Float64()-0.5) * float64(rng.IntN(2))
		case 4:
			xs[i] = []float64{math.Inf(-1), -2, 0, math.Copysign(0, -1), 5e-324, math.MaxFloat64, math.Inf(1)}[rng.IntN(7)]
		default:
			xs[i] = 3
		}
	}
	return xs
}

func sameBits(a, b float64) bool {
	return math.Float64bits(a) == math.Float64bits(b) || a != a && b != b
}

func checkMannWhitney(t *testing.T, a, b []float64) {
	t.Helper()
	keepA, keepB := slices.Clone(a), slices.Clone(b)
	for _, greater := range []bool{false, true} {
		if got, want := mannWhitney(a, b, greater), refMannWhitney(a, b, greater); !sameBits(got, want) {
			t.Fatalf("greater=%v n=%d+%d: p = %v, enumeration gives %v\na=%v\nb=%v", greater, len(a), len(b), got, want, a, b)
		}
	}
	if !slices.Equal(a, keepA) || !slices.Equal(b, keepB) {
		t.Fatal("input changed")
	}
}

func TestMannWhitneyMatchesTheEnumerationOnEveryExactSize(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 1))
	sizes := 0
	for n := 1; n <= 60; n++ {
		for m := 1; m <= 60; m++ {
			if binomial(n+m, n) > exactLimit {
				continue
			}
			sizes++
			kind := sizes % 6
			checkMannWhitney(t, sampleOf(rng, kind, n), sampleOf(rng, (kind+rng.IntN(2))%6, m))
		}
	}
	if sizes < 400 {
		t.Fatalf("only %d pairs of sizes are exact", sizes)
	}
}

func TestMannWhitneyMatchesTheEnumerationOnEveryTieSplit(t *testing.T) {
	for size := 2; size <= 8; size++ {
		for ties := range 1 << (size - 1) {
			pooled := make([]float64, size)
			for i := 1; i < size; i++ {
				pooled[i] = pooled[i-1] + float64(ties>>(i-1)&1)
			}
			for pick := 1; pick < 1<<size-1; pick++ {
				var a, b []float64
				for i, v := range pooled {
					if pick>>i&1 == 1 {
						a = append(a, v)
					} else {
						b = append(b, v)
					}
				}
				checkMannWhitney(t, a, b)
			}
		}
	}
}

func TestMannWhitneyMatchesTheReferenceOnUnevenAndLargeSamples(t *testing.T) {
	rng := rand.New(rand.NewPCG(2, 2))
	for _, c := range [][2]int{{1, 500}, {500, 1}, {2, 700}, {3, 118}, {118, 3}, {4, 48}, {5, 29}, {10, 10}, {9, 11}, {10, 11}, {11, 11}, {40, 40}, {30, 200}, {700, 900}} {
		for kind := range 6 {
			checkMannWhitney(t, sampleOf(rng, kind, c[0]), sampleOf(rng, kind, c[1]))
		}
	}
}

func TestMaxPicksCoversTheExactRange(t *testing.T) {
	if binomial(2*maxPicks, maxPicks) > exactLimit || binomial(2*(maxPicks+1), maxPicks+1) <= exactLimit {
		t.Fatalf("maxPicks = %d does not bound the smaller side of an exact test", maxPicks)
	}
}

func TestMedianDeltaCIMatchesTheSortingBootstrap(t *testing.T) {
	rng := rand.New(rand.NewPCG(3, 3))
	for i := range 300 {
		n, m := 1+rng.IntN(25), 1+rng.IntN(25)
		if i%3 == 0 {
			n, m = 10, 10
		}
		if i%50 == 0 {
			n = 300
		}
		a, b := sampleOf(rng, i%6, n), sampleOf(rng, (i+rng.IntN(2))%6, m)
		if i%40 == 7 {
			a[0] = math.NaN()
		}
		conf := []float64{0.95, 0.5, 0.99, 0, 1}[rng.IntN(5)]
		lo, hi := MedianDeltaCI(a, b, conf)
		wantLo, wantHi := refMedianDeltaCI(a, b, conf)
		if !sameBits(lo, wantLo) || !sameBits(hi, wantHi) {
			t.Fatalf("conf %v: [%v, %v], want [%v, %v]\na=%v\nb=%v", conf, lo, hi, wantLo, wantHi, a, b)
		}
	}
}

func BenchmarkMannWhitneyP(b *testing.B) {
	rng := rand.New(rand.NewPCG(4, 4))
	for _, c := range []struct {
		name    string
		kind, n int
	}{{"continuous", 0, 5}, {"continuous", 0, 10}, {"ties", 1, 10}, {"nearconstant", 2, 10}, {"normal", 0, 20}} {
		x, y := sampleOf(rng, c.kind, c.n), sampleOf(rng, c.kind, c.n)
		b.Run(fmt.Sprintf("%s/n=%d", c.name, c.n), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				MannWhitneyP(x, y)
			}
		})
	}
}

func BenchmarkMedianDeltaCI(b *testing.B) {
	rng := rand.New(rand.NewPCG(5, 5))
	for _, n := range []int{5, 10, 20, 100} {
		x, y := sampleOf(rng, 0, n), sampleOf(rng, 0, n)
		b.Run(fmt.Sprintf("n=%d", n), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				MedianDeltaCI(x, y, 0.95)
			}
		})
	}
}
