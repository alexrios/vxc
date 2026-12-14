package util

import "fmt"

func Double(n int) int {
	return n * 2
}

func Tag(n int) string {
	return fmt.Sprintf("#%d", n)
}

func Unused() int {
	return 5
}
