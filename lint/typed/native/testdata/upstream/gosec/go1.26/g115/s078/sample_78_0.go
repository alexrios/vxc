package main

func shrPropCheck(x int) uint8 {
	if x > 0 && x < 4000 {
		return uint8(x >> 4) // 4000 >> 4 = 250
	}
	return 0
}
