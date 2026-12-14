package helper

import "fmt"

func Triple(n int) int {
	return n * 3
}

func Label(n int) string {
	return fmt.Sprintf("#%d", n)
}

func Orphan() int {
	return 11
}
