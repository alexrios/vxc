package main

import (
	"math"
)

func maxMinChecked(data []int) uint8 {
	var out uint8
	for i := 0; i < len(data); i++ {
		out = uint8(min(math.MaxUint8, max(0, data[i])))
	}
	return out
}
