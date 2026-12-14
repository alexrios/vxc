package main

import "math"

func rangeLoopSafe(data []int) uint8 {
	var out uint8
	for _, v := range data {
		if v > 0 && v < math.MaxUint8 {
			out = uint8(v)
		}
	}
	return out
}
