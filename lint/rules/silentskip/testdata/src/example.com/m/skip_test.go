package m

import "testing"

func TestBare(t *testing.T) {
	t.Skip()    // want `t.Skip without a reason`
	t.SkipNow() // want `t.SkipNow without a reason`
}

func BenchmarkBare(b *testing.B) {
	b.Skip() // want `t.Skip without a reason`
}

func TestNested(t *testing.T) {
	t.Run("sub", func(t *testing.T) {
		t.SkipNow() // want `t.SkipNow without a reason`
	})
	go func() { t.Skip() }() // want `t.Skip without a reason`
}

func helper(tb testing.TB) {
	tb.Skip() // want `t.Skip without a reason`
}

func FuzzBare(f *testing.F) {
	f.Skip() // want `t.Skip without a reason`
}
