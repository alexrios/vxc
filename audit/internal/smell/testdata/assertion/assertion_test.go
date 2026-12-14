package assertion

import (
	"testing"

	"example.com/assert"
)

func TestNoAssertion(t *testing.T) {
	got := Add(1, 2)
	_ = got
}

func TestOnlyLog(t *testing.T) {
	t.Log(Add(1, 2))
}

func TestErrorf(t *testing.T) {
	if got := Add(1, 2); got != 3 {
		t.Errorf("got %d", got)
	}
}

func TestPassesT(t *testing.T) {
	runCase(t)
}

func TestTestify(t *testing.T) {
	got, want := Add(1, 2), 3
	assert.Equal(t, got, want)
}

func TestPrefixedHelper(t *testing.T) {
	requireOK(Add(1, 2))
}

func TestPanics(t *testing.T) {
	if Add(1, 2) != 3 {
		panic("bad")
	}
}

func TestSubtests(t *testing.T) {
	t.Run("a", func(t *testing.T) {
		t.Fatal("x")
	})
}

func TestSubtestsNoAssertion(u *testing.T) {
	for range 2 {
		u.Parallel()
		_ = Add(1, 2)
	}
}

func TestSkipOnly(t *testing.T) {
	t.Skip("later")
}

func TestEmpty(t *testing.T) {}

func TestParallelOnly(t *testing.T) {
	t.Parallel()
	t.Helper()
}

func Testlower(t *testing.T) {}

func TestNotATest(t *testing.T, extra int) {}
