package main

func testXOR(x uint8) int8 {
	if x < 128 {
		y := ^x        // [0, 127] -> [128, 255]
		return int8(y) // Unsafe //@ diag("G115: integer overflow conversion uint8 -> int8")
	}
	return 0
}
