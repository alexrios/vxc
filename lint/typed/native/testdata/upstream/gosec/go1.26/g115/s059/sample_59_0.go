package main

import "math"

func main() {
	u := uint64(math.MaxUint64)
	i := int64(u) //@ diag("G115: integer overflow conversion uint64 -> int64")
	_ = i
}
