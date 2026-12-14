package main

func remPropCheck(x int) uint8 {
	if x > -100 {
		y := x % 10 // range [-9, 9]
		if y >= 0 {
			return uint8(y)
		}
	}
	return 0
}
