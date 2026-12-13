package m

import "testing"

type skipper struct{}

func (skipper) Skip(string) {}

func TestReasons(t *testing.T) {
	t.Skip("no database")
	t.Skipf("no %s", "database")
	t.Skip(reason())
	t.Skip(args()...)
	Skip()
	skipper{}.Skip("x")
}

func reason() string { return "r" }

func args() []any { return nil }

func Skip() {}
