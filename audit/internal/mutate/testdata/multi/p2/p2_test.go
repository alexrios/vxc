package p2

import "testing"

func TestNeg(t *testing.T) {
	if !Neg(-1) || Neg(1) {
		t.Fatal("wrong")
	}
}
