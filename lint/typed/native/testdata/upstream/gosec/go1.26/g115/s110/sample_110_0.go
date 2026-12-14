package main

func mulOverflow64(x uint64) uint8 {
	if x >= 1 && x <= 2 {
		return uint8(x * 0x8000000000000001) //@ diag("G115: integer overflow conversion uint64 -> uint8")
	}
	return 0
}
