package main

import (
	"fmt"
)

func main() {
	var a byte = '\xff'
	b := int64(a)
	fmt.Println(b)
}
