package main

import (
	"fmt"
	"math"
	"math/rand"
)

func main() {
	a := rand.Int63() //@ diag("G404: Use of weak random number generator (math/rand or math/rand/v2 instead of crypto/rand)")
	if math.MinInt32 <= a && math.MaxInt32 >= a {
		b := int32(a)
		fmt.Printf("%d\n", b)
	}
	panic("out of range")
}
