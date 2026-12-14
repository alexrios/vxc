package main

import (
	"fmt"
	"math/rand"
)

func main() {
	val := rand.Int() //@ diag("G404: Use of weak random number generator (math/rand or math/rand/v2 instead of crypto/rand)")
	val16 := -val
	if val16 > -10 && val16 < -1 {
		v := int16(val16)
		fmt.Println(uint(-v))
	}
}
