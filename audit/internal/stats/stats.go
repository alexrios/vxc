// Package stats holds the order statistics shared by the perf, insights and profiling tools.
package stats

import (
	"math"
	"math/rand/v2"
	"slices"
)

const exactLimit = 300_000

// Median returns the middle of xs, the mean of the two middle values for an even count, or 0 when xs is empty.
func Median(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	s := slices.Clone(xs)
	slices.Sort(s)
	m := len(s) / 2
	if len(s)%2 == 0 {
		return (s[m-1] + s[m]) / 2
	}
	return s[m]
}

// MannWhitneyP is the two-sided p-value of the Mann-Whitney U test of a against b.
// Small samples use the exact permutation distribution with midranks; larger ones the normal approximation with tie correction.
func MannWhitneyP(a, b []float64) float64 {
	return mannWhitney(a, b, false)
}

// MannWhitneyGreater is the one-sided p-value that a tends to be larger than b, exact for small samples and normal with tie correction otherwise.
func MannWhitneyGreater(a, b []float64) float64 {
	return mannWhitney(a, b, true)
}

func mannWhitney(a, b []float64, greater bool) float64 {
	n, m := len(a), len(b)
	if n == 0 || m == 0 {
		return 1
	}
	ranks := midranks(append(slices.Clone(a), b...))
	var obs float64
	for _, r := range ranks[:n] {
		obs += r
	}
	mean := float64(n) * float64(n+m+1) / 2
	if binomial(n+m, n) <= exactLimit {
		return exactP(ranks, n, obs, mean, greater)
	}
	return normalP(ranks, n, m, obs, mean, greater)
}

func midranks(pooled []float64) []float64 {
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

func binomial(n, k int) float64 {
	r := 1.0
	for i := 1; i <= k; i++ {
		r = r * float64(n-k+i) / float64(i)
	}
	return r
}

func exactP(ranks []float64, n int, obs, mean float64, greater bool) float64 {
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

func normalP(ranks []float64, n, m int, obs, mean float64, greater bool) float64 {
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

const (
	bootstrapRounds = 2000
	bootstrapSeed   = 0x5eed
)

// MedianDelta is the relative change of the median of after against the median of before, (after-before)/before, or 0 when before has median 0.
func MedianDelta(before, after []float64) float64 {
	base := Median(before)
	if base == 0 {
		return 0
	}
	return (Median(after) - base) / base
}

// MedianDeltaCI is the percentile bootstrap interval, at confidence conf (for example 0.95), of MedianDelta over resampled before and after.
// The resampling is seeded, so the same samples always give the same interval; it returns 0, 0 when either side is empty.
func MedianDeltaCI(before, after []float64, conf float64) (lo, hi float64) {
	if len(before) == 0 || len(after) == 0 {
		return 0, 0
	}
	rng := rand.New(rand.NewPCG(bootstrapSeed, bootstrapSeed))
	deltas := make([]float64, bootstrapRounds)
	x, y := make([]float64, len(before)), make([]float64, len(after))
	for i := range deltas {
		resample(rng, x, before)
		resample(rng, y, after)
		deltas[i] = MedianDelta(x, y)
	}
	slices.Sort(deltas)
	tail := (1 - conf) / 2
	return deltas[int(tail*float64(bootstrapRounds-1))], deltas[int(math.Ceil((1-tail)*float64(bootstrapRounds-1)))]
}

func resample(rng *rand.Rand, dst, src []float64) {
	for i := range dst {
		dst[i] = src[rng.IntN(len(src))]
	}
}
