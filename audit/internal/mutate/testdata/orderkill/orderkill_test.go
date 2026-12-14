package orderkill

import "testing"

func busy() {
	n := 0
	for i := 0; i < 30000000; i++ {
		n += i
	}
	_ = n
}

func TestCheapest(t *testing.T) {
	Add(1)
}

func TestAFirst(t *testing.T) {
	busy()
	Add(1)
}

func TestBAfterA(t *testing.T) {
	busy()
	Add(1)
	if state < -3 {
		t.Fatal("state out of range")
	}
}
