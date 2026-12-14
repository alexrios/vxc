package p

func Pattern(x int) int {
	a := x * 2
	b := a + 3
	c := b * b
	d := c - a
	e := d / 2
	f := e + b
	return f
}

func Other(x int) int {
	a := x * 2
	b := a + 3
	c := b * b
	d := c - a
	e := d / 2
	f := e + b
	g := f * 3
	return g
}

func Again(x int) int {
	a := x * 2
	b := a + 3
	c := b * b
	d := c - a
	e := d / 2
	f := e + b
	return f + 1
}
