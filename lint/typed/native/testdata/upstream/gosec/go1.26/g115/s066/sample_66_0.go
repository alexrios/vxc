package main

func negProp(y int) uint16 {
	if y > -10 && y < 0 {
		x := -y
		return uint16(x)
	}
	return 0
}
