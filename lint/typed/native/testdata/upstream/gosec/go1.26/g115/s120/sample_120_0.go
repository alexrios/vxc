package main

import (
	"fmt"
	"math/rand"
)

func main() {
	val := rand.Int() //@ diag("G404: Use of weak random number generator (math/rand or math/rand/v2 instead of crypto/rand)")
	val8 := -val
	if val8 > -10 && val8 < -1 {
		v := int8(val8)
		fmt.Println(uint(-v))
	}
}
