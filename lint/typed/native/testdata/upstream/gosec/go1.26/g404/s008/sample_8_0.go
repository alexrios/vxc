package main

import (
	"math/rand/v2"
)

func main() {
	bad := rand.IntN(10) //@ diag("G404: Use of weak random number generator (math/rand or math/rand/v2 instead of crypto/rand)")
	println(bad)
}
