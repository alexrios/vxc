package main

import "fmt"

func main() {
	s := make([]byte, 4)
	for i := range 3 {
		x := s[i+2] //@ diag("G602: slice index out of range")
		fmt.Println(x)
	}
}
