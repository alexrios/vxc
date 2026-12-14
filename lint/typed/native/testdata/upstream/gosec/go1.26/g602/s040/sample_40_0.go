package main

import "fmt"

func main() {
	s := make([]byte, 2)
	for i := 0; i < 3; i++ {
		x := s[i+2] //@ diag("G602: slice index out of range")
		fmt.Println(x)
	}
}
