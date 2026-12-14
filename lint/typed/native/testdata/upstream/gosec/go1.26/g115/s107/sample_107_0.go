package main

func inverseMulSafe(x int) uint8 {
	// x * 10 < 100 => x < 10
	if x*10 < 100 && x >= 0 {
		return uint8(x) // Safe
	}
	return 0
}
