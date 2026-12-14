package fixture

import "testing"

func TestRank(t *testing.T) {
	if SlowRegexp(45000) != 45000 || Helper(90000000) == 0 {
		t.Fatal("rank workload failed")
	}
}
