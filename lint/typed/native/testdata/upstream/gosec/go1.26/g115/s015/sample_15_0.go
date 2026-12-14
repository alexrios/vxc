package main

import (
	"fmt"
)

func main() {
	a := "A\xFF"
	b := int64(a[0])
	fmt.Printf("%d\n", b)
}
