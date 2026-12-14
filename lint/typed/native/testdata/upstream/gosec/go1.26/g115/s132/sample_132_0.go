package main

// only lower bound check, missing upper (unsafe)
func loopMissingUpper(data []int) uint8 {
	var out uint8
	for i := 0; i < len(data); i++ {
		if data[i] >= 0 {
			out = uint8(data[i]) //@ diag("G115: integer overflow conversion int -> uint8")
		}
	}
	return out
}
