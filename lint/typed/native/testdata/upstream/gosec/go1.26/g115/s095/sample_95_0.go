package main

func shlOverflow(x uint64) uint16 {
	if x < 256 {
		return uint16(x << 9) // max 255 << 9 = 130560. Overflows uint16. //@ diag("G115: integer overflow conversion uint64 -> uint16")
	}
	return 0
}
