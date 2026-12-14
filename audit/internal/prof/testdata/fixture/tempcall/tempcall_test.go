package tempcall

import "testing"

func TestViaHelper(t *testing.T) {
	_ = scratch(t)
}

func TestInSubtest(t *testing.T) {
	t.Run("sub", func(t *testing.T) {
		_ = t.TempDir()
	})
}

func TestPlain(t *testing.T) {
	s := make([]byte, 100)
	_ = s
}
