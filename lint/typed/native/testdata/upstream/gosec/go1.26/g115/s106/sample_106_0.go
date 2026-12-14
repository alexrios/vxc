package main

func inverseShrSafe(x int) uint8 {
	// x >> 2 < 10 => x < 40 (approx 10 << 2)
	// Actually [0, 39] >> 2 is [0, 9]. 40 >> 2 is 10.
	// So distinct x < 40.
	if x>>2 < 10 && x >= 0 {
		return uint8(x) // Safe
	}
	return 0
}
