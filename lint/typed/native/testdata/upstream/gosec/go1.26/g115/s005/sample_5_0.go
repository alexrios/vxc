package main

import (
	"fmt"
	"math"
)

func main() {
	var a int32 = math.MaxInt32
	b := uint32(a)
	fmt.Println(b)
}
