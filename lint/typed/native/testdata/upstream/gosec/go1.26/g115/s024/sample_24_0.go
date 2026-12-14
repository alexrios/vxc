package main

import (
	"fmt"
	"strconv"
)

func main() {
	var a string = "13"
	b, _ := strconv.ParseUint(a, 10, 8)
	c := uint8(b)
	fmt.Printf("%d\n", c)
}
