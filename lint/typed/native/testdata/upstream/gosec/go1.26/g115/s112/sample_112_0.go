package main

func testCommutativeAdd(x int) uint8 {
	if 10+x < 30 && x > 0 {
		return uint8(x) // Safe [1, 19]
	}
	return 0
}
