package main

import (
	"fmt"
)

func main() {
	a := []int{1, 2, 3}
	b := uint32(len(a)) //@ diag("G115: integer overflow conversion int -> uint32")
	fmt.Println(b)
}
