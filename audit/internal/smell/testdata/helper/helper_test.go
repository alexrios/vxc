package helper

import "testing"

func failIf(t *testing.T, err error) {
	if err != nil {
		t.Fatalf("err: %v", err)
	}
}

func failIfTB(tb testing.TB, err error) {
	if err != nil {
		tb.Error(err)
	}
}

func okHelper(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func logOnly(t *testing.T) {
	t.Log("x")
}

func runner(t *testing.T) {
	t.Run("a", func(t *testing.T) {
		t.Fatal("inner")
	})
}

type suite struct{}

func (suite) fail(t *testing.T) {
	t.Fatal("method")
}

func BenchmarkX(b *testing.B) {
	b.Fatal("x")
}

func ExampleX(t *testing.T) {
	t.Fatal("x")
}
