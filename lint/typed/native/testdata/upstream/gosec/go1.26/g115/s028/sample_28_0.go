package main

import (
	"fmt"
	"math"
	"math/rand"
)

func main() {
	a := rand.Int63() //@ diag("G404: Use of weak random number generator (math/rand or math/rand/v2 instead of crypto/rand)")
	if a < 0 {
		panic("out of range")
	}
	if a > math.MaxUint32 {
		panic("out of range")
	}
	b := uint32(a)
	fmt.Printf("%d\n", b)
}
