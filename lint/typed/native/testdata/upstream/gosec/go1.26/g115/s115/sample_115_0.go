package main

func testInvQuo(x int64) uint8 {
	if x > 0 && x/10 < 5 {
		return uint8(x) // Safe: x < 50
	}
	return 0
}
