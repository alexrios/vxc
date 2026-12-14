package main

import "fmt"

func main() {
	s := make([]byte, 0, 4)
	// 3-index slice exceeding capacity
	x := s[:2:5] //@ diag("G602: slice bounds out of range")
	fmt.Println(x)
}
