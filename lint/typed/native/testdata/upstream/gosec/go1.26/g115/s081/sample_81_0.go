package main

func shrPropComplex(x int) uint8 {
	if x > 0 && x < 1000 {
		y := x >> 2 // y is [0, 250]
		return uint8(y)
	}
	return 0
}
