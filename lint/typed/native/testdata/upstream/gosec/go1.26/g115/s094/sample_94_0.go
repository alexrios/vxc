package main

func shlProp(x uint64) uint16 {
	if x < 256 {
		return uint16(x << 8) // max 255 << 8 = 65280. Fits in uint16 (65535)
	}
	return 0
}
