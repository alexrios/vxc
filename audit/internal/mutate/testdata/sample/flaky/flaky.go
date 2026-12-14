package flaky

func Stable() int {
	return 1
}

func Other() int {
	return 2
}

func Double(x int) int {
	return x * 2
}
