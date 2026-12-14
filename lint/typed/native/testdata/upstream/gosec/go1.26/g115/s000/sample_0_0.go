package main

import (
	"fmt"
	"math"
)

func main() {
	var a uint32 = math.MaxUint32
	b := int32(a) //@ diag("G115: integer overflow conversion uint32 -> int32")
	fmt.Println(b)
}
