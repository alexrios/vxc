package main

func shlCondition(x int) uint8 {
	// if x << 2 < 100
	// x range is inferred.
	// x*4 < 100 => x < 25.
	// uint8(x) is safe.
	if (x<<2) < 100 && x >= 0 {
		return uint8(x)
	}
	return 0
}
