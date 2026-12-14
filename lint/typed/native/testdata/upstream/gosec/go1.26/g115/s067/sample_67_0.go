package main

func minMaxProp(a, b int) uint16 {
	if a > 0 && a < 10 && b > 0 && b < 20 {
		x := min(a, b)
		y := max(a, b)
		return uint16(x + y)
	}
	return 0
}
