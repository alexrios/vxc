package main

import (
	"fmt"
	"math"
)

func main() {
	var a uint16 = math.MaxUint16
	b := int32(a)
	fmt.Println(b)
}
