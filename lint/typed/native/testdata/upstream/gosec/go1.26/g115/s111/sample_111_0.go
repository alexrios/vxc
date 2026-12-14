package main

type T int64

func testChangeType(x T) int8 {
	if x > 0 && x < 100 {
		return int8(x) // Propagate through ChangeType (T is int64-based)
	}
	return 0
}
