package allocs

import "testing"

func TestAlloc4MiB(t *testing.T) {
	allocate(sliceCount(64))
	release()
}

func TestAlloc16MiB(t *testing.T) {
	allocate(256)
	release()
}

func TestNoAlloc(t *testing.T) {
	if got := Sum(1000); got != 499500 {
		t.Fatalf("sum = %d", got)
	}
}

func TestParallelTop(t *testing.T) {
	t.Parallel()
	sink = make([]byte, 64<<10)
}
