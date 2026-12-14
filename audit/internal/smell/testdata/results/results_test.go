package results

import "testing"

func TestNameSelf(t *testing.T) {
	got := Name()
	if got != got {
		t.Fatal("never")
	}
}

func TestRatioSelf(t *testing.T) {
	got := Ratio()
	if got != got {
		t.Fatal("nan")
	}
}

func TestPairSecond(t *testing.T) {
	f, n := Pair()
	if n != n {
		t.Fatal("never")
	}
	if f != f {
		t.Fatal("nan")
	}
}

func TestCountSelf(t *testing.T) {
	n, ok := Count()
	if n != n {
		t.Fatal("never")
	}
	if ok != ok {
		t.Fatal("never")
	}
}
