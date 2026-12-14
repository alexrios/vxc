package main

import "fmt"

func main() {
	x := int64(-1)
	y := uint64(x) //@ diag("G115: integer overflow conversion int64 -> uint64")
	fmt.Println(y)
}
