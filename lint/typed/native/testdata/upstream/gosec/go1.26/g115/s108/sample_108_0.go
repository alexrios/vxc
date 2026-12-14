package main

func mulMinUpdate(x int) uint8 {
	// x > 10. x * 2 > 20.
	// if x < 50. x * 2 < 100.
	// result [22, 100]. Fits uint8.
	// Hits MUL minValue update (recursive tightens forward).
	if x > 10 && x < 50 {
		return uint8(x * 2)
	}
	return 0
}
