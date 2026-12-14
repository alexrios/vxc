package main

func testInvFlippedQuo(x int) uint16 {
	if x > 0 && 10000/x < 5 {
		return uint16(x) // Unsafe: x > 2000. //@ diag("G115: integer overflow conversion int -> uint16")
	}
	return 0
}
