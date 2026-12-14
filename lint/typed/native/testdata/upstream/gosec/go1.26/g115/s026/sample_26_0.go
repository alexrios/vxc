package main

import (
	"fmt"
	"strconv"
)

func main() {
	var a string = "13"
	b, _ := strconv.ParseUint(a, 10, 31)
	c := int32(b)
	fmt.Printf("%d\n", c)
}
