package main

import (
	"fmt"
	"math/rand"
)

func main() {
	val := rand.Int() //@ diag("G404: Use of weak random number generator (math/rand or math/rand/v2 instead of crypto/rand)")
	val32 := -val
	if val32 > -10 && val32 < -1 {
		v := int32(val32)
		fmt.Println(uint(-v))
	}
}
