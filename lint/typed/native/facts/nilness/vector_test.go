package nilness

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestVectorAgainstDense(t *testing.T) {
	rng := rand.New(rand.NewPCG(11, 23))
	check := func(got vector, want []ValueNilness) {
		t.Helper()
		if got.size != len(want) {
			t.Fatalf("size %d, want %d", got.size, len(want))
		}
		for i, v := range want {
			if got.at(i) != v {
				t.Fatalf("index %d: %v, want %v", i, got.at(i), v)
			}
		}
	}
	mutate := func(base vector, old []ValueNilness) (vector, []ValueNilness) {
		s := state{m: base}
		a := slices.Clone(old)
		for range rng.IntN(20) {
			i := rng.IntN(10 * chunkSize)
			v := ValueNilness{Nilness(rng.IntN(6)), Nilness(rng.IntN(6))}
			s.put(i, v)
			if i >= len(a) {
				a = append(a, make([]ValueNilness, i+1-len(a))...)
			}
			a[i] = v
		}
		check(base, old)
		check(s.m, a)
		return s.m, a
	}
	for range 500 {
		base, orig := mutate(vector{}, nil)
		a, x := mutate(base, orig)
		b, y := mutate(base, orig)
		n := max(len(x), len(y))
		xx, yy := make([]ValueNilness, n), make([]ValueNilness, n)
		copy(xx, x)
		copy(yy, y)
		if (dense{}).equals(a, b) != slices.Equal(xx, yy) {
			t.Fatal("equality differs")
		}
		want := make([]ValueNilness, n)
		for i := range want {
			want[i] = (lattice{}).Merge(xx[i], yy[i])
		}
		if len(x) == 0 {
			want = y
		} else if len(y) == 0 {
			want = x
		}
		z := (dense{}).merge(a, b)
		check(z, want)
		mutate(z, want)
		check(a, x)
		check(b, y)
	}
}
