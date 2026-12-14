package main

func loopUnsafe(data []int) uint8 {
	var out uint8
	for _, v := range data {
		out = uint8(v) //@ diag("G115: integer overflow conversion int -> uint8")
	}
	return out
}
