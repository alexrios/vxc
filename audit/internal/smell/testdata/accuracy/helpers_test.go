package accuracy

import "testing"

type box struct{ n int }

func (b *box) Set(n int) { b.n = n }

func newBox(t *testing.T) *box {
	t.Helper()
	return &box{}
}

func logBox(t *testing.T, b *box) {
	t.Logf("n=%d", b.n)
}

func checkEq(t *testing.T, got, want int) {
	t.Helper()
	if got != want {
		t.Errorf("got %d, want %d", got, want)
	}
}

func viaWrapper(t *testing.T, got int) {
	checkEq(t, got, 1)
}

func viaRun(t *testing.T) {
	t.Run("a", func(t *testing.T) {
		t.Fatal("x")
	})
}

func pingA(t *testing.T) {
	pingB(t)
}

func pingB(t *testing.T) {
	pingA(t)
}

type is struct{ t *testing.T }

func newIs(t *testing.T) *is {
	return &is{t: t}
}

func (a *is) Equal(got, want int) {
	if got != want {
		a.t.Errorf("got %d, want %d", got, want)
	}
}

func MustInt(s string) int { return len(s) }

func Checksum(s string) int { return len(s) }
