package main

func mulProp(x int) uint8 {
	if x >= 0 && x < 20 {
		return uint8(x * 10) // [0, 190] -> fits in uint8 (255)
	}
	return 0
}
