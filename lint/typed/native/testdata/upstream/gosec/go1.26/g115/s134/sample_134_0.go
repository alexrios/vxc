package main

import (
	"math"
)

func minMaxChecked(data []int) uint8 {
	var out uint8
	for i := 0; i < len(data); i++ {
		out = uint8(max(0, min(math.MaxUint8, data[i])))
	}
	return out
}
