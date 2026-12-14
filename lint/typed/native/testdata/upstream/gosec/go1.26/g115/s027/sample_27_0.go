package main

import (
	"fmt"
	"strconv"
)

func main() {
	var a string = "13"
	b, _ := strconv.ParseInt(a, 10, 8)
	c := uint8(b) //@ diag("G115: integer overflow conversion int64 -> uint8")
	fmt.Printf("%d\n", c)
}
