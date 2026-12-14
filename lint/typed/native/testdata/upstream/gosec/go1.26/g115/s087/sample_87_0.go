package main

func mulOverflow(x int) uint8 {
	if x >= 0 && x < 30 {
		return uint8(x * 10) // [10, 290] -> overflows uint8 //@ diag("G115: integer overflow conversion int -> uint8")
	}
	return 0
}
