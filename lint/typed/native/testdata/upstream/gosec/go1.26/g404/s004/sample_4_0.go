package main

import (
	"crypto/rand"
	mrand "math/rand/v2"
)

func main() {
	good, _ := rand.Read(nil)
	println(good)
	bad := mrand.Int32() //@ diag("G404: Use of weak random number generator (math/rand or math/rand/v2 instead of crypto/rand)")
	println(bad)
}
