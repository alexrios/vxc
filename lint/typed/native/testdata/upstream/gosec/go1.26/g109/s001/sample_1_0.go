package main

import (
	"fmt"
	"strconv"
)

func main() {
	bigValue, err := strconv.Atoi("32768")
	if err != nil {
		panic(err)
	}
	if int16(bigValue) < 0 { //@ diag("G115: integer overflow conversion int -> int16"), diag("G109: Potential Integer overflow made by strconv.Atoi result conversion to int16/32")
		fmt.Println(bigValue)
	}
}
