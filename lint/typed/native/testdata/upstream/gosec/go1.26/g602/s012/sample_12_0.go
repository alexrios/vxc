package main

import "fmt"

func main() {

	s := make([]int, 0, 30)
	doStuff(s)
	x := make([]int, 20)
	y := x[10:]
	doStuff(y)
	z := y[5:]
	doStuff(z)
}

func doStuff(x []int) {
	newSlice := x[:10] //@ diag("G602: slice bounds out of range")
	fmt.Println(newSlice)
	newSlice2 := x[:6] //@ diag("G602: slice bounds out of range")
	fmt.Println(newSlice2)
}
