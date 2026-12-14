package core

var Scale = 2

func Double(n int) int {
	return n * Scale
}

func Triple(n int) int {
	return n * 3
}

func Quad(n int) int {
	return Double(Double(n))
}
