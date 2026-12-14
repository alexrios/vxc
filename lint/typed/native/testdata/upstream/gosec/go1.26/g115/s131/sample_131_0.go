package main

func loopWithBounds(data []int) uint8 {
	var out uint8
	for i := 0; i < len(data); i++ {
		if data[i] >= 0 && data[i] < 256 {
			out = uint8(data[i])
		}
	}
	return out
}
