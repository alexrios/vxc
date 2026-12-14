package cmpcb

import (
	"testing"

	"fixture/cmp"
)

func TestCallbackInsideSliceCompare(t *testing.T) {
	cmp.CompareSlice(1 << 10)
}

func TestCallbackOutsideSliceCompare(t *testing.T) {
	cmp.CompareOne(1 << 10)
}

func TestPlain(t *testing.T) {
	s := make([]byte, 100)
	_ = s
}
