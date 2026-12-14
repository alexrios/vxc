package main

import (
	"fmt"
	"math/rand"
)

func main() {
	a := rand.Int63() //@ diag("G404: Use of weak random number generator (math/rand or math/rand/v2 instead of crypto/rand)")
	if a >= 0 {
		panic("no positivity allowed")
	}
	b := uint64(-a)
	fmt.Printf("%d\n", b)
}
