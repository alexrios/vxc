package ledger

import "example.com/corpus/helper"

func Total(items []int) int {
	sum := 0
	for _, n := range items {
		sum += helper.Triple(n)
	}
	return sum
}
