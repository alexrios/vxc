package main

import (
	"math"
)

func foo(items []string) uint32 {
	x := cap(items)
	if x > math.MaxUint32 {
		return math.MaxUint32
	}
	return uint32(x)
}
