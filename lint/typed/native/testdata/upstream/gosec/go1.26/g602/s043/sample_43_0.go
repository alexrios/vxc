package main

import "fmt"

func main() {
	var a [10]int
	idx := 12
	fmt.Println(a[idx]) //@ diag("G602: slice index out of range")
}
