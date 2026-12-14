package main

import (
	"fmt"
	"math/rand"
)

func main() {
	val := rand.Int() //@ diag("G404: Use of weak random number generator (math/rand or math/rand/v2 instead of crypto/rand)")
	val8 := -val
	if val8 >= -129 && val8 < -1 { // -129 is not representable in int8
		v := int8(val8) //@ diag("G115: integer overflow conversion int -> int8")
		fmt.Println(uint(-v))
	}
}
