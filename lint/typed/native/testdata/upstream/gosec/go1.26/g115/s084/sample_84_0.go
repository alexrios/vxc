package main

func quoProp(x int) uint8 {
	if x >= 0 && x < 2000 {
		return uint8(x / 10) // [0, 199] -> fits in uint8
	}
	return 0
}
