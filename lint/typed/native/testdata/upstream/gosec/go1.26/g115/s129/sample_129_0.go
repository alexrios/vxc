package main

func continueLoopSafe(data []int) uint8 {
	var out uint8
	for _, v := range data {
		if v < 0 || v > 255 {
			continue
		}
		out = uint8(v)
	}
	return out
}
