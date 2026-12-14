package main

func rhsOpFallback(x int) uint8 {
	// 100 > x << 2 => x << 2 < 100 => x < 25
	if 100 > x<<2 && x >= 0 {
		return uint8(x)
	}
	return 0
}
