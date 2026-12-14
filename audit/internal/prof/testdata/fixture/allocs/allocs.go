package allocs

import "os"

var kept [][]byte

var sink []byte

func allocate(slices int) {
	kept = make([][]byte, 0, slices)
	for range slices {
		kept = append(kept, make([]byte, 64<<10))
	}
}

func release() {
	kept = nil
}

var grow = os.Getenv("ALLOCS_GROW") != ""

func sliceCount(n int) int {
	if grow {
		return 2 * n
	}
	return n
}

func Sum(n int) int {
	total := 0
	for i := range n {
		total += i
	}
	return total
}
