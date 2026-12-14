package main

func shlMinUpdate(x int) uint8 {
	// x > 10 -> x in [11, Max]
	// x << 2 -> [44, Max]
	if x > 10 && x < 20 {
		return uint8(x << 2) // [44, 76] fits uint8
	}
	return 0
}
