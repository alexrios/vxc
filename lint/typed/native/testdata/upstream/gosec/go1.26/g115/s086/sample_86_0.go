package main

func quoProp(x int) int8 {
	if x < 0 && x > -1000 {
		return int8(x / 10) // [-99, 0] -> fits in int8
	}
	return 0
}
