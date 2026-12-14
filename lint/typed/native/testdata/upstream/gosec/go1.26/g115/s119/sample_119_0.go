package main

import (
	"fmt"
	"math/rand"
)

func main() {
	ten := 10
	ptr := &ten

	if rand.Intn(2) == 0 { //@ diag("G404: Use of weak random number generator (math/rand or math/rand/v2 instead of crypto/rand)")
		*ptr = 20
	} else {
		*ptr = 30
	}
	// ptr now points to 20 or 30. Union is [20, 30].

	val := *ptr
	configVal := uint(val)
	// Both 20 and 30 are safe for int conversion on 64-bit systems.

	inputSlice := []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}
	if len(inputSlice) <= int(configVal) {
		fmt.Println("hello world!")
	}
}
