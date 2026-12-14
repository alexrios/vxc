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
	if results.Value >= math.MinInt32 && results.Value <= math.MaxInt32 {
		convertedValue := int32(results.Value)
		fmt.Println(convertedValue)
	}
	panic("value out of range for int32")
}
