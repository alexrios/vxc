package main

import (
	"math/rand"
)

func main() {
	gen := rand.New(rand.NewSource(10)) //@ diag("G404: Use of weak random number generator (math/rand or math/rand/v2 instead of crypto/rand)")
	bad := gen.Int()
	println(bad)
}
