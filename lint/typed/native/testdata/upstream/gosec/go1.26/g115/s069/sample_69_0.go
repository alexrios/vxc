package main

func remSigned(y int) uint16 {
	x := y % 10 // range -9..9
	if x >= 0 {
		return uint16(x)
	}
	return 0
}
