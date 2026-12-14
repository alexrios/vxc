package suitestate

import "testing"

func TestScaled(t *testing.T) {
	if got := Scaled(2); got != 2 && got != 6 {
		t.Fatalf("Scaled(2) = %d", got)
	}
}
