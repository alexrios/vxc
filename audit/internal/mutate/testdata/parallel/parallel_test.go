package parallel

import "testing"

func TestDouble(t *testing.T) {
	t.Parallel()
	if Double(3) != 6 {
		t.Fatal("Double")
	}
}

func TestUnchecked(t *testing.T) {
	t.Parallel()
	_ = Unchecked(1)
}
