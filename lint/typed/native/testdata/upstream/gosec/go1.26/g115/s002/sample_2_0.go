package main

import (
	"fmt"
	"math"
)

func main() {
	var a uint32 = math.MaxUint32
	b := uint16(a) //@ diag("G115: integer overflow conversion uint32 -> uint16")
	fmt.Println(b)
}
