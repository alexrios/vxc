package main

func addProp(x uint8) uint16 {
	// x is 0..255. y = x + 10 is 10..265.
	return uint16(x + 10)
}
func subProp(x uint8) uint16 {
	y := int(x)
	if y > 20 && y < 100 {
		return uint16(y - 10)
	}
	return 0
}
func subFlipped(x int) uint16 {
	if x > 0 && x < 10 {
		return uint16(20 - x)
	}
	return 0
}
