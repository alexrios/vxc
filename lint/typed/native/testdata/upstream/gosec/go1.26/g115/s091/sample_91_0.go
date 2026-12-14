package main

func mulNegProp(x int) uint8 {
	if x > -10 && x < 0 {
		return uint8(x * -5) // [-9, -1] * -5 -> [5, 45] -> fits in uint8
	}
	return 0
}
