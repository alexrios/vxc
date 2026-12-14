package main

import "strconv"

func parseExplicit(s string) {
	v, _ := strconv.ParseInt(s, 10, 64)
	if v > 0 && v < 100 {
		_ = uint8(v)
	}
	u, _ := strconv.ParseUint(s, 10, 64)
	if u < 100 {
		_ = uint8(u)
	}
}
