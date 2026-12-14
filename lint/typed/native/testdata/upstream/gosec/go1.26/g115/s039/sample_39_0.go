package main

import (
	"fmt"
	"math/rand"
)

func main() {
	a := rand.Int63() //@ diag("G404: Use of weak random number generator (math/rand or math/rand/v2 instead of crypto/rand)")
	if a == 3 || a == 4 {
		b := int32(a)
		fmt.Printf("%d\n", b)
	}
	panic("out of range")
}
