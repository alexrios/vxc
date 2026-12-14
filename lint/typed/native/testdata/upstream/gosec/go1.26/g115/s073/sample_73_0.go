package main

func negExplicit(y int) uint16 {
	if y > -10 && y < -5 {
		x := -y
		return uint16(x)
	}
	return 0
}
func subFlippedExplicit(y int) uint16 {
	if y > 60 && y < 90 {
		return uint16(100 - y)
	}
	return 0
}
func addExplicit(y int) uint16 {
	if y > 10 && y < 20 {
		return uint16(y + 100)
	}
	return 0
}
