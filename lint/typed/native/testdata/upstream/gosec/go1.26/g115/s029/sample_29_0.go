package main

import (
	"fmt"
	"math/rand"
)

func main() {
	a := rand.Int63() //@ diag("G404: Use of weak random number generator (math/rand or math/rand/v2 instead of crypto/rand)")
	if a < 0 {
		panic("out of range")
	}
	b := uint32(a) //@ diag("G115: integer overflow conversion int64 -> uint32")
	fmt.Printf("%d\n", b)
}
