package fixture

import "testing"

func TestSlow(t *testing.T) {
	if SlowRegexp(30000) != 30000 {
		t.Fatal("regexp mismatch")
	}
}

func TestFast(t *testing.T) {
	if Helper(60000000) == 0 {
		t.Fatal("zero")
	}
}

func TestBoth(t *testing.T) {
	SlowRegexp(10000)
	Fast(100000)
	Twice(3)
	for range 1000 {
		Spin(20000)
	}
}
