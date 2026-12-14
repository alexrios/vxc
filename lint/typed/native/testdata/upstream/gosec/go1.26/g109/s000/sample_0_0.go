package main

import (
	"fmt"
	"strconv"
)

func main() {
	bigValue, err := strconv.Atoi("2147483648")
	if err != nil {
		panic(err)
	}
	value := int32(bigValue) //@ diag("G109: Potential Integer overflow made by strconv.Atoi result conversion to int16/32"), diag("G115: integer overflow conversion int -> int32")
	fmt.Println(value)
}
