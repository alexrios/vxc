package main

func remOp(x int) uint16 {
	y := x % 10
	if y >= 0 {
		return uint16(y)
	}
	return 0
}
