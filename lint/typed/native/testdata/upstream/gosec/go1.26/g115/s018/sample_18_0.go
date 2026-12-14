package main

import (
	"fmt"
	"math"
	"math/rand"
)

func main() {
	a := rand.Int63() //@ diag("G404: Use of weak random number generator (math/rand or math/rand/v2 instead of crypto/rand)")
	if a < math.MinInt32 {
		panic("out of range")
	}
	if a > math.MaxInt32 {
		panic("out of range")
	}
	b := int32(a)
	fmt.Printf("%d\n", b)
}
