package stats

import (
	"math"
	"testing"
)

func TestMedian(t *testing.T) {
	cases := []struct {
		name string
		in   []float64
		want float64
	}{
		{"empty", nil, 0},
		{"odd", []float64{3, 1, 2}, 2},
		{"even", []float64{4, 1, 3, 2}, 2.5},
	}
	for _, c := range cases {
		if got := Median(c.in); got != c.want {
			t.Errorf("%s: Median = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestMedianDoesNotMutate(t *testing.T) {
	in := []float64{3, 1, 2}
	Median(in)
	if in[0] != 3 || in[1] != 1 || in[2] != 2 {
		t.Fatalf("input reordered: %v", in)
	}
}

func TestMannWhitneyPSeparatedExact(t *testing.T) {
	p := MannWhitneyP([]float64{10, 11, 12, 13, 14}, []float64{1, 2, 3, 4, 5})
	if math.Abs(p-2.0/252) > 1e-9 {
		t.Fatalf("p = %v, want %v", p, 2.0/252)
	}
}

func TestMannWhitneyPIdentical(t *testing.T) {
	if p := MannWhitneyP([]float64{1, 2, 3, 4, 5}, []float64{1, 2, 3, 4, 5}); p != 1 {
		t.Fatalf("p = %v, want 1", p)
	}
}

func TestMannWhitneyPLargeNormal(t *testing.T) {
	big, small := make([]float64, 40), make([]float64, 40)
	for i := range big {
		big[i], small[i] = float64(100+i), float64(i)
	}
	if p := MannWhitneyP(big, small); p > 1e-6 {
		t.Fatalf("p = %v, want below 1e-6", p)
	}
}

func TestMannWhitneyPIsSymmetric(t *testing.T) {
	a, b := []float64{1, 5, 9, 12}, []float64{2, 3, 4, 20}
	if x, y := MannWhitneyP(a, b), MannWhitneyP(b, a); math.Abs(x-y) > 1e-12 {
		t.Fatalf("p(a,b) = %v, p(b,a) = %v", x, y)
	}
}

func TestMannWhitneyEmptySide(t *testing.T) {
	if MannWhitneyP(nil, []float64{1}) != 1 || MannWhitneyGreater([]float64{1}, nil) != 1 {
		t.Fatal("empty side must give p = 1")
	}
}

func TestMannWhitneyGreaterSeparated(t *testing.T) {
	p := MannWhitneyGreater([]float64{10, 11, 12, 13, 14}, []float64{1, 2, 3, 4, 5})
	if math.Abs(p-1.0/252) > 1e-9 {
		t.Fatalf("p = %v, want %v", p, 1.0/252)
	}
}

func TestMannWhitneyGreaterIsOneSided(t *testing.T) {
	if p := MannWhitneyGreater([]float64{1, 2, 3, 4, 5}, []float64{10, 11, 12, 13, 14}); p < 0.9 {
		t.Fatalf("p = %v, want above 0.9", p)
	}
}

func TestMannWhitneyGreaterIdentical(t *testing.T) {
	a := []float64{4, 4, 4, 4}
	if p := MannWhitneyGreater(a, a); p != 1 {
		t.Fatalf("p = %v, want 1", p)
	}
}

func TestMannWhitneyGreaterLargeNormal(t *testing.T) {
	big, small := make([]float64, 40), make([]float64, 40)
	for i := range big {
		big[i], small[i] = float64(100+i), float64(i)
	}
	if p := MannWhitneyGreater(big, small); p > 1e-6 {
		t.Fatalf("p = %v, want below 1e-6", p)
	}
	if p := MannWhitneyGreater(small, big); p < 0.999 {
		t.Fatalf("reverse p = %v, want above 0.999", p)
	}
}

func TestMedianDelta(t *testing.T) {
	if got := MedianDelta([]float64{10, 10, 10}, []float64{12, 12, 12}); math.Abs(got-0.2) > 1e-12 {
		t.Fatalf("delta = %v, want 0.2", got)
	}
	if got := MedianDelta([]float64{0, 0}, []float64{5}); got != 0 {
		t.Fatalf("delta over zero base = %v, want 0", got)
	}
}

func TestMedianDeltaCIContainsDeltaAndIsDeterministic(t *testing.T) {
	before := []float64{10, 10.2, 9.9, 10.1, 10.3, 9.8, 10.0, 10.2}
	after := []float64{12, 12.2, 11.9, 12.1, 12.3, 11.8, 12.0, 12.2}
	lo, hi := MedianDeltaCI(before, after, 0.95)
	d := MedianDelta(before, after)
	if !(lo <= d && d <= hi) || lo <= 0 {
		t.Fatalf("ci [%v, %v] must contain %v and exclude 0", lo, hi, d)
	}
	lo2, hi2 := MedianDeltaCI(before, after, 0.95)
	if lo != lo2 || hi != hi2 {
		t.Fatal("interval is not deterministic")
	}
}

func TestMedianDeltaCIIncludesZeroForSameDistribution(t *testing.T) {
	a := []float64{10, 12, 9, 11, 10.5, 9.5, 11.5, 10}
	b := []float64{10.5, 11.5, 9.2, 10.8, 10, 9.9, 11, 10.2}
	if lo, hi := MedianDeltaCI(a, b, 0.95); lo > 0 || hi < 0 {
		t.Fatalf("ci [%v, %v] must straddle 0", lo, hi)
	}
}

func TestMedianDeltaCIEmpty(t *testing.T) {
	if lo, hi := MedianDeltaCI(nil, []float64{1}, 0.95); lo != 0 || hi != 0 {
		t.Fatalf("got [%v, %v], want [0, 0]", lo, hi)
	}
}
