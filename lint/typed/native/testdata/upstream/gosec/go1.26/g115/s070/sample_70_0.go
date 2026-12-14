package main

func bitwiseProp(y int) uint16 {
	if (y & 0xFF) < 100 {
		return uint16(y & 0xFF)
	}
	return 0
}
func shiftProp(y uint16) uint8 {
	if (y >> 4) < 10 {
		return uint8(y >> 4)
	}
	return 0
}
