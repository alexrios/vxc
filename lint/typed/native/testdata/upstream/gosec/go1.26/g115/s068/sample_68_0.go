package main

func subFlippedBound(y int) uint16 {
	if (100-y) > 0 && (100-y) < 50 {
		return uint16(100 - y)
	}
	return 0
}
