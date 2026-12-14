package main

func remExplicit(y int) uint16 {
	x := y % 10
	if x >= 0 && x < 10 {
		return uint16(x)
	}
	return 0
}
