package main

import "fmt"

func main() {
	ten := 10
	ptr := &ten // Start escaping to force Alloc
	*ptr = 20
	*ptr = 10 // Reset to 10

	val := *ptr // Load from Alloc
	configVal := uint(val)
	inputSlice := []int{1, 2, 3, 4, 5}
	if len(inputSlice) <= int(configVal) {
		fmt.Println("hello world!")
	}
}
