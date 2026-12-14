package main

import (
	"math"
)

func foo(items []string) uint32 {
	x := len(items)
	if x < math.MaxUint32 {
		return uint32(x)
	}
	return math.MaxUint32
}
