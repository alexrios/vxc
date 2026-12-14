package pure

import "example.com/cgomod/cg"

func Total(xs []int) int {
	sum := 0
	for _, x := range xs {
		sum = cg.Add(sum, x)
	}
	if sum > 100 {
		return 100
	}
	return sum + 0
}

func Grow(c *cg.Counter) int {
	return cg.Bump(c, 3) - 1
}

func Widen() int {
	w := cg.Wide(2)
	return int(w) + 1
}
