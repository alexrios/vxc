package main

func quoNegProp(x int) uint8 {
	if x > -100 && x < -10 {
		return uint8(x / -5) // [-99, -11] / -5 -> [2, 19] -> fits in uint8
	}
	return 0
}
