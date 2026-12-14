package main

import "fmt"

func main() {

	s := make([]byte, 0, 4)
	x := s[:2]
	y := x[:10] //@ diag("G602: slice bounds out of range")
	fmt.Println(y)
}
