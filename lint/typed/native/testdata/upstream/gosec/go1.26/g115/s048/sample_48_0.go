package main

func sneakyNEQ(a int) uint {
	if a == 3 || a != 4 {
		return uint(a)
	}
	panic("not supported")
}
