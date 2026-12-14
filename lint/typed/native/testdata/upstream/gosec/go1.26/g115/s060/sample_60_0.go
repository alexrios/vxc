package main

func checkGEQ(x int) uint64 {
	if x >= 10 {
		return uint64(x)
	}
	return 0
}
func checkGTR(x int) uint64 {
	if x > 10 {
		return uint64(x)
	}
	return 0
}
