package main

import (
	"fmt"
	"strconv"
)

func main() {
	a, err := strconv.ParseUint("100", 10, 16)
	if err != nil {
		panic("parse error")
	}
	b := uint16(a)
	fmt.Printf("%d\n", b)
}
