package main

import (
	"fmt"
	"math"
)

func main() {
	var a int32 = math.MaxInt32
	b := int16(a) //@ diag("G115: integer overflow conversion int32 -> int16")
	fmt.Println(b)
}
