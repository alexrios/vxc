package main

import "fmt"

func main() {

	s := make([]int, 0, 4)
	doStuff(s)
}

func doStuff(x []int) {
	newSlice := x[:10] //@ diag("G602: slice bounds out of range")
	fmt.Println(newSlice)
}
