package main

func andOp(x int) uint16 {
	return uint16(x & 0xFF)
}
func shrOp(x int) uint16 {
	if x >= 0 && x <= 0xFFFF {
		y := uint16(x)
		return uint16(y >> 4)
	}
	return 0

}
