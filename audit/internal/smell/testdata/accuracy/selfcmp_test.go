package accuracy

import (
	"testing"

	"example.com/assert"
)

func TestNaNIdiom(t *testing.T) {
	got := unknown()
	if got != got {
		t.Fatal("nan")
	}
}

func TestSelectorSelf(t *testing.T) {
	r := struct{ v float64 }{}
	if r.v == r.v {
		t.Fatal("never")
	}
}

func TestParamTyped(t *testing.T) {
	check := func(n int) {
		if n == n {
			t.Error("never")
		}
	}
	check(1)
}

func TestFloatParam(t *testing.T) {
	check := func(f float64) {
		if f != f {
			t.Error("nan")
		}
	}
	check(1)
}

func TestLiteralInt(t *testing.T) {
	n := 5
	if n == n {
		t.Fatal("never")
	}
}

func TestLiteralFloat(t *testing.T) {
	n := 5.5
	if n == n {
		t.Fatal("never")
	}
}

func TestStringSlice(t *testing.T) {
	s := "hello"[1:3]
	if s != s {
		t.Fatal("never")
	}
}

func TestLenSelf(t *testing.T) {
	out := []int{1}
	if len(out) != len(out) {
		t.Fatal("never")
	}
}

func TestMixedAssignments(t *testing.T) {
	n := 5
	n = unknown()
	if n == n {
		t.Fatal("maybe")
	}
}

func TestAsserterSelf(t *testing.T) {
	x := unknown()
	assert.Equal(t, x, x)
}
