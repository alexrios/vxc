package main

import (
	"fmt"
	"math"
)

func main() {
	var a uint = math.MaxUint
	b := int64(a) //@ diag("G115: integer overflow conversion uint -> int64")
	fmt.Println(b)
}
