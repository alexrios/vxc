package main

func shlSafeCheck(x int) uint16 {
	if x > 0 && x < 10 {
		return uint16(x << 4) // max 9 << 4 = 144. Fits.
	}
	return 0
}
