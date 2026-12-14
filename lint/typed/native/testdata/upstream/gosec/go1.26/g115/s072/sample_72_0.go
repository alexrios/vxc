package main

func addPropRel(x int) uint16 {
	if (x+10) < 100 && (x+10) > 0 {
		return uint16(x + 10)
	}
	return 0
}
