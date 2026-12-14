package main

func testDoubleReturn(x int) (uint8, uint16) {
	if x > 0 && x < 10 {
		return uint8(x), uint16(x)
	}
	return 0, 0
}
