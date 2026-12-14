package main

func issue1577RangeChecked(v int64) byte {
	if v < -128 || v > 255 {
		return 0
	}
	return byte(v)
}
