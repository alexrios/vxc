package pure

import (
	"testing"

	"example.com/cgomod/cg"
)

func TestTotal(t *testing.T) {
	if Total([]int{1, 2, 3}) != 6 || Total([]int{200}) != 100 {
		t.Fatal("total")
	}
	if Widen() != 4 {
		t.Fatal("widen")
	}
	if Grow(&cg.Counter{}) != 5 {
		t.Fatal("grow")
	}
}
