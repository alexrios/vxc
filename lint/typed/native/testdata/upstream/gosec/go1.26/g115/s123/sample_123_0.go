package main

import (
	"fmt"
	"math/rand"
)

func main() {
	val8 := rand.Int()           //@ diag("G404: Use of weak random number generator (math/rand or math/rand/v2 instead of crypto/rand)")
	if val8 < 129 && val8 >= 0 { // 128 is not representable in int8
		v := int8(val8) //@ diag("G115: integer overflow conversion int -> int8")
		fmt.Println(uint(v))
	}
}
