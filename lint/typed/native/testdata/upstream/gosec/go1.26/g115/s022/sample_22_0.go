package main

import (
	"fmt"
	"math"
)

func main() {
	var a int32 = math.MaxInt32
	if a < math.MinInt32 && a > math.MaxInt32 {
		panic("out of range")
	}
	var b int64 = int64(a) * 2
	c := int32(b) //@ diag("G115: integer overflow conversion int64 -> int32")
	fmt.Printf("%d\n", c)
}
