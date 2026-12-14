package main

import "math/rand"

func main() {
	bad := rand.Int() //@ diag("G404: Use of weak random number generator (math/rand or math/rand/v2 instead of crypto/rand)")
	println(bad)
}
