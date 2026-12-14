package main

func checkNEQ(x int) uint64 {
	if x != 10 {
		return 0
	}
	// x == 10 here
	return uint64(x)
}
