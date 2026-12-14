package main

func minMaxCheck(a, b int) uint16 {
	if a > 0 && a < 10 && b > 10 && b < 20 {
		return uint16(min(a, b) + max(a, b))
	}
	return 0
}
