package main

import "fmt"

func main() {

	s := make([]byte, 4)

	fmt.Println(s[5]) //@ diag("G602: slice index out of range")

}
