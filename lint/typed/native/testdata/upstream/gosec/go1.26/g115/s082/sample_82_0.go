package main

func remPropComplex(x int) int8 {
	if x > -100 && x < 100 {
		y := x % 10 // y is [-9, 9]
		return int8(y)
	}
	return 0
}
