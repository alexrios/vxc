package main

// only upper bound check, missing lower (unsafe)
func loopMissingLower(data []int) uint8 {
	var out uint8
	for i := 0; i < len(data); i++ {
		if data[i] <= 255 {
			out = uint8(data[i]) //@ diag("G115: integer overflow conversion int -> uint8")
		}
	}
	return out
}
