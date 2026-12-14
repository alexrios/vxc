package scale

import (
	"math"
	"testing"
)

func series(sizes []int, f func(n float64) float64) [][]int64 {
	out := make([][]int64, len(sizes))
	for i, n := range sizes {
		for r := 0; r < 7; r++ {
			out[i] = append(out[i], int64(f(float64(n))*(1+0.002*float64(r))))
		}
	}
	return out
}

func TestBestFitUsesTheTailWhenLinearTermHidesTheCurve(t *testing.T) {
	sizes := []int{64, 128, 256, 512, 1024, 2048, 4096, 8192}
	ns := series(sizes, func(n float64) float64 { return 1000*n + 2*n*n })
	if f, ok := fitExponent(sizes, ns); ok && proven(f) {
		t.Fatalf("whole-range fit already proves it: %+v", f)
	}
	f, ok := bestFit(sizes, ns)
	if !ok || f.Exp < minExponent {
		t.Errorf("tail fit missed the quadratic term: %+v ok=%v", f, ok)
	}
}

func TestBestFitRejectsLinearithmic(t *testing.T) {
	sizes := []int{64, 128, 256, 512, 1024, 2048, 4096, 8192}
	ns := series(sizes, func(n float64) float64 { return 100 * n * math.Log2(n) })
	if f, ok := bestFit(sizes, ns); ok {
		t.Errorf("n log n reported as superlinear: %+v", f)
	}
}

func TestBestFitRejectsFewSizesWithoutTail(t *testing.T) {
	sizes := []int{64, 128, 256, 512}
	ns := series(sizes, func(n float64) float64 { return 1000*n + 2*n*n })
	if _, ok := bestFit(sizes, ns); ok {
		t.Error("four sizes with a hidden quadratic term must not be proven")
	}
}
