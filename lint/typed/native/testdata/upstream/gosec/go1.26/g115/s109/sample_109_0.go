package main

func quoMinUpdate(x int) uint8 {
	// x > 20. x / 2 > 10.
	// x < 100. x / 2 < 50.
	// result [10, 50]. Fits uint8.
	// Hits QUO minValue update.
	if x > 20 && x < 100 {
		return uint8(x / 2)
	}
	return 0
}
