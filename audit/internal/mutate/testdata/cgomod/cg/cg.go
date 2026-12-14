package cg

/*
static int add(int a, int b) { return a + b; }
*/
import "C"

type Counter struct{ N int }

func Add(a, b int) int {
	return int(C.add(C.int(a), C.int(b)))
}

func Bump(c *Counter, by int) int {
	if by > 0 {
		c.N += by
	}
	return c.N * 2
}

func Wide(a int32) C.int {
	return C.int(a) + 1
}
