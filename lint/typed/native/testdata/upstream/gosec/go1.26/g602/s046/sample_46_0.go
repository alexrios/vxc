package main

import "fmt"

func main() {
	s := make([]int, 5)
	idx := -1
	fmt.Println(s[idx]) //@ diag("G602: slice index out of range")
}
