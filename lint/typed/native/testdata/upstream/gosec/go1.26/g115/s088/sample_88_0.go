package main

func mulProp(x int) uint8 {
	if x < 0 && x > -10 {
		return uint8(x * 10) // [-90, 0] -> negative //@ diag("G115: integer overflow conversion int -> uint8")
	}
	return 0
}
