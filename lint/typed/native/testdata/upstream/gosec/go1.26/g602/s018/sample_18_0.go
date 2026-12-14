package main

import "fmt"

func main() {
	s := make([]byte, 2)
	fmt.Println(s[1])
	s = make([]byte, 0)
	fmt.Println(s[1]) //@ diag("G602: slice index out of range")
}
