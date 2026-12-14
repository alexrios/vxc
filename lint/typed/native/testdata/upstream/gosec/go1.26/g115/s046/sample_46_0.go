package main

import (
	"fmt"
	"math"
	"math/rand"
)

func main() {
	a := rand.Int63() //@ diag("G404: Use of weak random number generator (math/rand or math/rand/v2 instead of crypto/rand)")
	if a < math.MinInt32 || a > math.MaxInt32 {
		panic("out of range")
	}
	// checked value is incremented by 1 before conversion which is unsafe
	b := int32(a + 1) //@ diag("G115: integer overflow conversion int64 -> int32")
	fmt.Printf("%d\n", b)
}
