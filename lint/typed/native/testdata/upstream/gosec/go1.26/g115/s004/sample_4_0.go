package main

import (
	"fmt"
	"math"
)

func main() {
	var a int16 = math.MaxInt16
	b := int32(a)
	fmt.Println(b)
}
