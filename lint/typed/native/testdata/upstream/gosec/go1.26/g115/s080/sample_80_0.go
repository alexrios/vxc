package main

func shrFallback(x uint16) uint8 {
	return uint8(x >> 8) // computeRange fallback: uint16.Max >> 8 = 255 (fits uint8)
}
func remSignedFallback(x int) int8 {
	return int8(x % 10) // computeRange fallback: [-9, 9] fits int8
}
