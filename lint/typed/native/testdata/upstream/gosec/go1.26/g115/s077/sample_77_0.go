package main

func andPropCheck(x int) uint8 {
	if x > 1000 {
		return uint8(x & 0x7F) // x & 0x7F is [0, 127]
	}
	return 0
}
