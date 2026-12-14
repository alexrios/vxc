package gateskip

func Fn(n int) int {
	if n < 0 {
		return 0
	}
	a := n * 2
	b := a + 3
	c := b - 1
	d := c * 5
	return d + n
}
