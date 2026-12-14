package main

func checkThenArithmetic(a int) uint {
	if a >= 0 && a < 10 {
		return uint(a + 1)
	}
	panic("not supported")
}
