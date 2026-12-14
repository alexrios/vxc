package main

import "strconv"

func parse64(s string) uint32 {
	v, _ := strconv.ParseUint(s, 10, 64)
	if v < 1000 {
		return uint32(v)
	}
	return 0
}
