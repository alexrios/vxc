package main

import "fmt"

func main() {

	s := make([]byte, 0)

	fmt.Println(s[3:]) //@ diag("G602: slice bounds out of range")

}
