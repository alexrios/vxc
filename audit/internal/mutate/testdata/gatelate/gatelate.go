package gatelate

func Double(n int) int {
	if n < 0 {
		return 0
	}
	return n * 2
}

func Pad(n int) int {
	a := n + 1
	b := a - 2
	c := b * 3
	d := c + 4
	return d - 5
}
