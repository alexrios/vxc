package main

func issue1577UnsafeUpper(v int64) byte {
	if v < -128 || v > 256 {
		return 0
	}
	return byte(v) //@ diag("G115: integer overflow conversion int64 -> byte")
}
