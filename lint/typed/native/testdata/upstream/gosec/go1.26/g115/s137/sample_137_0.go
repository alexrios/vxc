package main

func issue1577UnsafeLower(v int64) byte {
	if v < -129 || v > 255 {
		return 0
	}
	return byte(v) //@ diag("G115: integer overflow conversion int64 -> byte")
}
