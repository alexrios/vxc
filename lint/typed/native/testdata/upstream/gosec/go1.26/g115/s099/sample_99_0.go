package main

func remUint(x uint) uint8 {
	// x is uint (non-negative).
	// x % 10 -> range [0, 9].
	// Fits in uint8.
	return uint8(x % 10)
}
