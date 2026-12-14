package main

func inverseAddSafe(x int) uint8 {
	// x + 1000 < 1010 => x < 10
	// If we miss inverse op, we see x < 1010 (unsafe)
	if x+1000 < 1010 && x >= 0 {
		return uint8(x) // Safe
	}
	return 0
}
