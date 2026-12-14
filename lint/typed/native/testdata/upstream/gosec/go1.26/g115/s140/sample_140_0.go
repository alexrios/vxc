package main

// uint -> int is same platform word size
func uintToInt(v uint) int {
	return int(v)
}

// int -> uint is same platform word size
func intToUint(v int) uint {
	return uint(v)
}

// uintptr -> uint is same platform word size
func uintptrToUint(v uintptr) uint {
	return uint(v)
}
