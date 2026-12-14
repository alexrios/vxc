package main

func inverseSubUnsafe(x int) uint8 {
	// x - 1000 < 10 => x < 1010
	// If we miss inverse op, we see x < 10 (safe)
	// Actually unsafe.
	if x-1000 < 10 && x >= 0 {
		return uint8(x) // Unsafe //@ diag("G115: integer overflow conversion int -> uint8")
	}
	return 0
}
