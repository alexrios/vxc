package main

import (
	"fmt"
	"strconv"
)

func main() {
	var a string = "13"
	b, _ := strconv.ParseInt(a, 10, 32)
	c := int32(b)
	fmt.Printf("%d\n", c)
}
