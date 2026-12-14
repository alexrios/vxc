package main

import "fmt"

func main() {
	a := 10
	a -= 20
	a += 30
	configVal := uint(a)
	inputSlice := []int{1, 2, 3, 4, 5}
	if len(inputSlice) <= int(configVal) {
		fmt.Println("hello world!")
	}
}
