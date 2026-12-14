package insights

import (
	"math"
	"testing"
)

func TestWilsonLowerKnownValues(t *testing.T) {
	cases := []struct {
		k, n int
		want float64
	}{
		{0, 0, 0},
		{10, 10, 0.7225},
		{0, 10, 0},
		{1, 1, 0.2065},
	}
	for _, c := range cases {
		if got := WilsonLower(c.k, c.n); math.Abs(got-c.want) > 0.001 {
			t.Fatalf("WilsonLower(%d,%d) = %.4f, want %.4f", c.k, c.n, got, c.want)
		}
	}
}

func TestWilsonLowerGrowsWithEvidence(t *testing.T) {
	if WilsonLower(1, 2) >= WilsonLower(10, 20) {
		t.Fatalf("more trials at the same rate must raise the lower bound")
	}
}
