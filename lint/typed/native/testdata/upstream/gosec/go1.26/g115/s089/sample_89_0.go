package main

func quoProp(x int) uint8 {
	if x < 0 && x > -1000 {
		return uint8(x / 10) // [-99, 0] -> negative //@ diag("G115: integer overflow conversion int -> uint8")
	}
	return 0
}
