package gateskip

import "testing"

func TestNegative(t *testing.T) {
	if Fn(-1) != 0 {
		t.Fatal("negative")
	}
}

func TestWeak(t *testing.T) {
	Fn(1)
}
