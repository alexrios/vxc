package main

func mulProp(x int) int8 {
	if x < 0 && x > -10 {
		return int8(x * 10) // [-100, 0] -> fits in int8
	}
	return 0
}
