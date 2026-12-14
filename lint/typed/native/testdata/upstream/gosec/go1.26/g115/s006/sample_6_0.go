package main

import (
	"fmt"
	"math"
)

func main() {
	var a uint = math.MaxUint
	b := int16(a) //@ diag("G115: integer overflow conversion uint -> int16")
	fmt.Println(b)
}
