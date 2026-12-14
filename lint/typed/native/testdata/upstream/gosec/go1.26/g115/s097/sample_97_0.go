package main

func shlUnsafeCheck(x int) uint16 {
	if x > 0 && x < 10000 {
		return uint16(x << 4) // max 9999 << 4 = 159984. Overflows uint16. //@ diag("G115: integer overflow conversion int -> uint16")
	}
	return 0
}
