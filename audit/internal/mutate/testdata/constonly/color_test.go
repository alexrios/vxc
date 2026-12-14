package constonly

import "testing"

func TestCode(t *testing.T) {
	if Code(Red) != 31 {
		t.Fatal("red")
	}
}
