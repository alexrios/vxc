// Package stats holds the order statistics shared by the perf, insights and profiling tools.
package stats

import (
	"math"
	"math/rand/v2"
	"slices"
)

const (
	exactLimit   = 300_000
	maxPicks     = 10
	stackSamples = 64
	stackCells   = 2048
)

// Median returns the middle of xs, the mean of the two middle values for an even count, or 0 when xs is empty.
func Median(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	var stack [stackSamples]float64
	s := append(stack[:0], xs...)
	slices.Sort(s)
	return MedianSorted(s)
}

// MedianSorted is Median for values already in ascending order.
func MedianSorted(s []float64) float64 {
	if len(s) == 0 {
		return 0
	}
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
	var values [stackSamples]float64
	var ranked [stackSamples]int
	pooled := append(append(values[:0], a...), b...)
	ranks, obs, ties := doubledMidranks(ranked[:0], pooled[:n], pooled[n:])
	if all := binomial(n+m, n); all <= exactLimit {
		return exactP(ranks, n, obs, all, greater)
	}
	return normalP(n, m, float64(obs)/2, ties, greater)
}

// doubledMidranks sorts a and b and appends twice the midrank of every pooled value to ranks, in ascending order.
// obs is the sum of those of a, ties the sum of c*c*c-c over the groups of c equal values.
func doubledMidranks(ranks []int, a, b []float64) (sorted []int, obs int, ties float64) {
	slices.Sort(a)
	slices.Sort(b)
	for i, j := 0, 0; i+j < len(a)+len(b); {
		start, fromA := i+j, i
		var v float64
		if j == len(b) || i < len(a) && a[i] <= b[j] {
			v = a[i]
		} else {
			v = b[j]
		}
		for i < len(a) && a[i] == v {
			i++
		}
		for j < len(b) && b[j] == v {
			j++
		}
		rank := start + i + j + 1
		for range i + j - start {
			ranks = append(ranks, rank)
		}
		obs += (i - fromA) * rank
		c := float64(i + j - start)
		ties += c*c*c - c
	}
	return ranks, obs, ties
}

func binomial(n, k int) float64 {
	r := 1.0
	for i := 1; i <= k; i++ {
		r = r * float64(n-k+i) / float64(i)
	}
	return r
}

// exactP is the share, out of all picks of n of the ascending doubled midranks, of those with a sum at least as extreme as obs.
// It counts over the smaller side, whose sum mirrors that of the larger one.
func exactP(ranks []int, n, obs int, all float64, greater bool) float64 {
	size := len(ranks)
	if ranks[0] == ranks[size-1] {
		return 1
	}
	total := size * (size + 1)
	lo, hi := -1, obs
	if 2*n > size {
		n, obs = size-n, total-obs
		lo, hi = obs, total+1
	}
	if !greater {
		mean := n * (size + 1)
		if obs == mean {
			return 1
		}
		lo, hi = min(obs, 2*mean-obs), max(obs, 2*mean-obs)
	}
	return float64(countTails(ranks, n, lo, hi)) / all
}

// countTails counts the picks of k of the ascending ranks whose sum is at most lo or at least hi, by dynamic programming over the sums.
// Ranks are taken from the smallest one in units of their common divisor, which keeps the rows short; row j counts the picks of j ranks seen so far.
func countTails(ranks []int, k, lo, hi int) uint32 {
	size, base, unit := len(ranks), ranks[0], 0
	for _, r := range ranks {
		unit = gcd(r-base, unit)
	}
	lo, hi = lo-k*base, (hi-k*base+unit-1)/unit
	if lo >= 0 {
		lo /= unit
	}
	var row [maxPicks][]uint32
	var stack [stackCells]uint32
	free, widest := stack[:], 0
	for j := range k {
		if widest >= len(free) {
			free = make([]uint32, widest+1)
		}
		row[j], free = free[:1:widest+1], free[widest+1:]
		widest += (ranks[size-1-j] - base) / unit
	}
	row[0][0] = 1
	var hits uint32
	for i, r := range ranks {
		w := (r - base) / unit
		if i >= k-1 {
			last := row[k-1]
			for _, c := range last[:min(max(lo-w+1, 0), len(last))] {
				hits += c
			}
			for _, c := range last[min(max(hi-w, 0), len(last)):] {
				hits += c
			}
		}
		for j := min(k-1, i+1); j >= max(1, k-(size-1-i)); j-- {
			from := row[j-1]
			row[j] = row[j][:len(from)+w]
			to := row[j][w:]
			for s, c := range from {
				to[s] += c
			}
		}
	}
	return hits
}

func gcd(a, b int) int {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

func normalP(n, m int, obs, ties float64, greater bool) float64 {
	total := float64(n + m)
	mean := float64(n) * (total + 1) / 2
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
	x, y := newResampler(before), newResampler(after)
	var deltas [bootstrapRounds]float64
	for i := range deltas {
		base, now := x.median(rng), y.median(rng)
		if base != 0 {
			deltas[i] = (now - base) / base
		}
	}
	slices.Sort(deltas[:])
	tail := (1 - conf) / 2
	return deltas[int(tail*float64(bootstrapRounds-1))], deltas[int(math.Ceil((1-tail)*float64(bootstrapRounds-1)))]
}

// resampler draws samples with replacement and reads their median from the count of draws of each sorted value.
type resampler struct {
	sorted []float64
	rank   []int
	draws  []int
}

func newResampler(src []float64) *resampler {
	r := &resampler{sorted: slices.Clone(src), rank: make([]int, len(src)), draws: make([]int, len(src))}
	slices.Sort(r.sorted)
	for i, v := range src {
		r.rank[i], _ = slices.BinarySearch(r.sorted, v)
	}
	return r
}

func (r *resampler) median(rng *rand.Rand) float64 {
	n := len(r.rank)
	clear(r.draws)
	for range n {
		r.draws[r.rank[rng.IntN(n)]]++
	}
	at, seen := 0, r.draws[0]
	for seen <= (n-1)/2 {
		at++
		seen += r.draws[at]
	}
	low := r.sorted[at]
	if n%2 == 1 {
		return low
	}
	for seen <= n/2 {
		at++
		seen += r.draws[at]
	}
	return (low + r.sorted[at]) / 2
}
