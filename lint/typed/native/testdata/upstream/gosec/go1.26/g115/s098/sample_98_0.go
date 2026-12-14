package main

func shlCompute(x int) uint8 {
	// x & 0x0F -> range [0, 15]
	// 15 << 2 = 60. Fits in uint8.
	return uint8((x & 0x0F) << 2)
}
