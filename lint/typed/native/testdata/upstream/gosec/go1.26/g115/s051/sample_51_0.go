package main

func builtinMin(a, b int) uint16 {
	if a < 0 || a > 100 || b < 0 || b > 100 {
		return 0
	}
	result := min(a, b)
	return uint16(result)
}
