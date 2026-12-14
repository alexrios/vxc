package main

import (
	"fmt"
	"math"
)

type CustomStruct struct {
	Value int
}

func main() {
	results := CustomStruct{Value: 0}
	if results.Value < math.MinInt32 || results.Value > math.MaxInt32 {
		panic("value out of range for int32")
	}
	// checked value is decremented by 1 before conversion which is unsafe
	convertedValue := int32(results.Value - 1) //@ diag("G115: integer overflow conversion int -> int32")

	fmt.Println(convertedValue)
}
