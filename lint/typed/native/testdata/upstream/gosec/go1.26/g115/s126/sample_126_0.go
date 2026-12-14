package main

import (
	"fmt"
	"math/rand"
)

func main() {
	// Subtraction with Range Checks

	x := rand.Int() //@ diag("G404: Use of weak random number generator (math/rand or math/rand/v2 instead of crypto/rand)")
	y := rand.Int() //@ diag("G404: Use of weak random number generator (math/rand or math/rand/v2 instead of crypto/rand)")

	// Constrain x to [110, 120] -> MinX=110, MaxX=120
	// Constrain y to [10, 20]   -> MinY=10, MaxY=20
	if x >= 110 && x <= 120 && y >= 10 && y <= 20 {
		// z = x - y
		// MinZ = MinX - MaxY = 110 - 20 = 90
		// MaxZ = MaxX - MinY = 120 - 10 = 110
		z := x - y

		// int8 range: [-128, 127]
		// MaxZ (110) <= 127. Safe.
		// Expected error: 0
		v := int8(z)
		fmt.Println(v)
	}
}
