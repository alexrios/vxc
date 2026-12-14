package main

import (
	"fmt"
	"math/rand"
)

func main() {
	val8 := rand.Int() //@ diag("G404: Use of weak random number generator (math/rand or math/rand/v2 instead of crypto/rand)")
	if val8 < 128 && val8 >= 0 {
		v := int8(val8)
		fmt.Println(uint(v))
	}
}
