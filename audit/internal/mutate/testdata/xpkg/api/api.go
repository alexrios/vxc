package api

import "example.com/xpkg/util"

func Sum(items []int) int {
	total := 0
	for _, n := range items {
		total += util.Double(n)
	}
	return total
}
